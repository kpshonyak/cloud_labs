resource "random_password" "api_key" {
  length  = 40
  special = false
}

data "archive_file" "ingest" {
  type        = "zip"
  source_file = "${path.module}/../functions/build/ingest/bootstrap"
  output_path = "${path.module}/build/ingest.zip"
}

data "aws_iam_policy_document" "lambda_assume" {
  statement {
    actions = ["sts:AssumeRole"]
    principals {
      type        = "Service"
      identifiers = ["lambda.amazonaws.com"]
    }
  }
}

resource "aws_iam_role" "ingest" {
  name               = "${var.project}-ingest"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
}

resource "aws_iam_role_policy_attachment" "ingest_logs" {
  role       = aws_iam_role.ingest.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
}

data "aws_iam_policy_document" "ingest_sqs" {
  statement {
    actions   = ["sqs:SendMessage"]
    resources = [aws_sqs_queue.measurements.arn]
  }
}

resource "aws_iam_role_policy" "ingest_sqs" {
  name   = "send-to-measurements-queue"
  role   = aws_iam_role.ingest.id
  policy = data.aws_iam_policy_document.ingest_sqs.json
}

resource "aws_cloudwatch_log_group" "ingest" {
  name              = "/aws/lambda/${var.project}-ingest"
  retention_in_days = var.log_retention_days
}

resource "aws_lambda_function" "ingest" {
  function_name    = "${var.project}-ingest"
  role             = aws_iam_role.ingest.arn
  filename         = data.archive_file.ingest.output_path
  source_code_hash = data.archive_file.ingest.output_base64sha256

  runtime       = "provided.al2023" 
  handler       = "bootstrap"
  architectures = ["arm64"]
  memory_size   = 128
  timeout       = 5

  environment {
    variables = {
      QUEUE_URL     = aws_sqs_queue.measurements.url
      API_KEY       = random_password.api_key.result
      IMAGES_BUCKET = aws_s3_bucket.images.bucket
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.ingest,
    aws_iam_role_policy_attachment.ingest_logs,
  ]
}
