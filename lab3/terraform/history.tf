data "archive_file" "history" {
  type        = "zip"
  source_file = "${path.module}/../functions/build/history/bootstrap"
  output_path = "${path.module}/build/history.zip"
}

resource "aws_iam_role" "history" {
  name               = "${var.project}-history"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
}

resource "aws_iam_role_policy_attachment" "history_vpc" {
  role       = aws_iam_role.history.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaVPCAccessExecutionRole"
}

resource "aws_cloudwatch_log_group" "history" {
  name              = "/aws/lambda/${var.project}-history"
  retention_in_days = var.log_retention_days
}

resource "aws_lambda_function" "history" {
  function_name    = "${var.project}-history"
  role             = aws_iam_role.history.arn
  filename         = data.archive_file.history.output_path
  source_code_hash = data.archive_file.history.output_base64sha256

  runtime       = "provided.al2023"
  handler       = "bootstrap"
  architectures = ["arm64"]
  memory_size   = 128
  timeout       = 10

  vpc_config {
    subnet_ids         = aws_subnet.private[*].id
    security_group_ids = [aws_security_group.lambda.id]
  }

  environment {
    variables = {
      DATABASE_URL   = local.database_url
      API_KEY        = random_password.api_key.result
      DYNAMODB_TABLE = aws_dynamodb_table.raw.name
      IMAGES_BUCKET  = aws_s3_bucket.images.bucket
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.history,
    aws_iam_role_policy_attachment.history_vpc,
    aws_iam_role_policy.history_dynamodb,
    aws_vpc_endpoint.dynamodb,
    aws_vpc_security_group_egress_rule.lambda_to_dynamodb,
  ]
}

resource "aws_apigatewayv2_integration" "history" {
  api_id                 = aws_apigatewayv2_api.main.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.history.invoke_arn
  payload_format_version = "2.0"
}

resource "aws_apigatewayv2_route" "history" {
  api_id    = aws_apigatewayv2_api.main.id
  route_key = "GET /sensors/{sensor_id}/history"
  target    = "integrations/${aws_apigatewayv2_integration.history.id}"
}

resource "aws_apigatewayv2_route" "sensors" {
  api_id    = aws_apigatewayv2_api.main.id
  route_key = "GET /sensors"
  target    = "integrations/${aws_apigatewayv2_integration.history.id}"
}

resource "aws_lambda_permission" "api_history" {
  statement_id  = "AllowApiGatewayInvoke"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.history.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.main.execution_arn}/*/*"
}
