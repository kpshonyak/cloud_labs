data "aws_caller_identity" "current" {}

resource "aws_s3_bucket" "images" {
  bucket        = "${var.project}-images-${data.aws_caller_identity.current.account_id}"
  force_destroy = true
}

resource "aws_s3_bucket_public_access_block" "images" {
  bucket                  = aws_s3_bucket.images.id
  block_public_acls       = true
  block_public_policy     = true
  ignore_public_acls      = true
  restrict_public_buckets = true
}

resource "aws_s3_bucket_ownership_controls" "images" {
  bucket = aws_s3_bucket.images.id
  rule {
    object_ownership = "BucketOwnerEnforced"
  }
}

resource "aws_s3_bucket_server_side_encryption_configuration" "images" {
  bucket = aws_s3_bucket.images.id
  rule {
    apply_server_side_encryption_by_default {
      sse_algorithm = "AES256"
    }
  }
}

resource "aws_s3_bucket_lifecycle_configuration" "images" {
  bucket = aws_s3_bucket.images.id
  rule {
    id     = "expire-camera-snapshots"
    status = "Enabled"
    filter {
      prefix = "cameras/"
    }
    expiration {
      days = 7
    }
  }
}

data "aws_iam_policy_document" "images_tls_only" {
  statement {
    sid       = "DenyInsecureTransport"
    effect    = "Deny"
    actions   = ["s3:*"]
    resources = [aws_s3_bucket.images.arn, "${aws_s3_bucket.images.arn}/*"]
    principals {
      type        = "*"
      identifiers = ["*"]
    }
    condition {
      test     = "Bool"
      variable = "aws:SecureTransport"
      values   = ["false"]
    }
  }
}

resource "aws_s3_bucket_policy" "images" {
  bucket     = aws_s3_bucket.images.id
  policy     = data.aws_iam_policy_document.images_tls_only.json
  depends_on = [aws_s3_bucket_public_access_block.images]
}

data "archive_file" "uploadurl" {
  type        = "zip"
  source_file = "${path.module}/../functions/build/uploadurl/bootstrap"
  output_path = "${path.module}/build/uploadurl.zip"
}

resource "aws_iam_role" "uploadurl" {
  name               = "${var.project}-uploadurl"
  assume_role_policy = data.aws_iam_policy_document.lambda_assume.json
}

resource "aws_iam_role_policy_attachment" "uploadurl_logs" {
  role       = aws_iam_role.uploadurl.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaBasicExecutionRole"
}

data "aws_iam_policy_document" "uploadurl_s3" {
  statement {
    actions   = ["s3:PutObject"]
    resources = ["${aws_s3_bucket.images.arn}/cameras/*"]
  }
}

resource "aws_iam_role_policy" "uploadurl_s3" {
  name   = "put-camera-images"
  role   = aws_iam_role.uploadurl.id
  policy = data.aws_iam_policy_document.uploadurl_s3.json
}

resource "aws_cloudwatch_log_group" "uploadurl" {
  name              = "/aws/lambda/${var.project}-uploadurl"
  retention_in_days = var.log_retention_days
}

resource "aws_lambda_function" "uploadurl" {
  function_name    = "${var.project}-uploadurl"
  role             = aws_iam_role.uploadurl.arn
  filename         = data.archive_file.uploadurl.output_path
  source_code_hash = data.archive_file.uploadurl.output_base64sha256

  runtime       = "provided.al2023"
  handler       = "bootstrap"
  architectures = ["arm64"]
  memory_size   = 128
  timeout       = 5

  environment {
    variables = {
      IMAGES_BUCKET = aws_s3_bucket.images.bucket
      API_KEY       = random_password.api_key.result
    }
  }

  depends_on = [
    aws_cloudwatch_log_group.uploadurl,
    aws_iam_role_policy_attachment.uploadurl_logs,
    aws_iam_role_policy.uploadurl_s3,
  ]
}

resource "aws_apigatewayv2_integration" "uploadurl" {
  api_id                 = aws_apigatewayv2_api.main.id
  integration_type       = "AWS_PROXY"
  integration_uri        = aws_lambda_function.uploadurl.invoke_arn
  payload_format_version = "2.0"
}

resource "aws_apigatewayv2_route" "uploadurl" {
  api_id    = aws_apigatewayv2_api.main.id
  route_key = "POST /cameras/{sensor_id}/upload-url"
  target    = "integrations/${aws_apigatewayv2_integration.uploadurl.id}"
}

resource "aws_lambda_permission" "api_uploadurl" {
  statement_id  = "AllowApiGatewayInvoke"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.uploadurl.function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.main.execution_arn}/*/*"
}

data "aws_iam_policy_document" "read_camera_images" {
  statement {
    actions   = ["s3:GetObject"]
    resources = ["${aws_s3_bucket.images.arn}/cameras/*"]
  }
  statement {
    actions   = ["s3:ListBucket"]
    resources = [aws_s3_bucket.images.arn]
  }
}

resource "aws_iam_role_policy" "ingest_s3" {
  name   = "head-camera-images"
  role   = aws_iam_role.ingest.id
  policy = data.aws_iam_policy_document.read_camera_images.json
}

resource "aws_iam_role_policy" "history_s3" {
  name   = "read-camera-images"
  role   = aws_iam_role.history.id
  policy = data.aws_iam_policy_document.read_camera_images.json
}
