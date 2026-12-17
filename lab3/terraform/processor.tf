# Функція-обробник: тригер — нові повідомлення в черзі measurements.

data "archive_file" "processor" {
  type        = "zip"
  source_file = "${path.module}/../functions/build/processor/bootstrap"
  output_path = "${path.module}/build/processor.zip"
}

resource "aws_iam_role" "processor" {
  name               = "${var.project}-processor"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
}

# Журнали + створення мережевих інтерфейсів у VPC (без цього функція не стартує в VPC).
resource "aws_iam_role_policy_attachment" "processor_vpc" {
  role       = aws_iam_role.processor.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaVPCAccessExecutionRole"
}

# Права, які потрібні сервісу Lambda, щоб забирати повідомлення з черги
# від імені функції і видаляти успішно оброблені. Лише ця одна черга.
data "aws_iam_policy_document" "processor_sqs" {
  statement {
    actions = [
      "sqs:ReceiveMessage",
      "sqs:DeleteMessage",
      "sqs:ChangeMessageVisibility",
      "sqs:GetQueueAttributes",
    ]
    resources = [aws_sqs_queue.measurements.arn]
  }
}

resource "aws_iam_role_policy" "processor_sqs" {
  name   = "consume-measurements-queue"
  role   = aws_iam_role.processor.id
  policy = data.aws_iam_policy_document.processor_sqs.json
}

resource "aws_cloudwatch_log_group" "processor" {
  name              = "/aws/lambda/${var.project}-processor"
  retention_in_days = var.log_retention_days
}

resource "aws_lambda_function" "processor" {
  function_name    = "${var.project}-processor"
  role             = aws_iam_role.processor.arn
  filename         = data.archive_file.processor.output_path
  source_code_hash = data.archive_file.processor.output_base64sha256

  runtime       = "provided.al2023"
  handler       = "bootstrap"
  architectures = ["arm64"]
  memory_size   = 128
  timeout       = 10 # visibility timeout черги (60 с) = 6 × timeout

  vpc_config {
    subnet_ids         = aws_subnet.private[*].id
    security_group_ids = [aws_security_group.lambda.id]
  }

  environment {
    variables = {
      DATABASE_URL   = local.database_url
      DYNAMODB_TABLE = aws_dynamodb_table.raw.name
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.processor,
    aws_iam_role_policy_attachment.processor_vpc,
    aws_iam_role_policy.processor_dynamodb,
    aws_vpc_endpoint.dynamodb,
    aws_vpc_security_group_egress_rule.lambda_to_dynamodb,
  ]
}

# Тригер: сервіс Lambda сам опитує чергу і викликає функцію з пакетом повідомлень.
resource "aws_lambda_event_source_mapping" "processor" {
  event_source_arn = aws_sqs_queue.measurements.arn
  function_name    = aws_lambda_function.processor.arn

  batch_size                         = 10 # до 10 повідомлень за один виклик
  maximum_batching_window_in_seconds = 1  # або скільки набралося за 1 с

  # Функція повертає список невдалих повідомлень — повторюються лише вони.
  function_response_types = ["ReportBatchItemFailures"]

  # Не більше 2 одночасних виконань обробника: залишає місце приймачу
  # (ліміт акаунта — 10) і обмежує кількість з'єднань до бази.
  scaling_config {
    maximum_concurrency = 2
  }

  depends_on = [aws_iam_role_policy.processor_sqs]
}
