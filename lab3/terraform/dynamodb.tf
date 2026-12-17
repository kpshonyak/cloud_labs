resource "aws_dynamodb_table" "raw" {
  name         = "${var.project}-raw"
  billing_mode = "PAY_PER_REQUEST"
  hash_key     = "sensor_id"
  range_key    = "measured_at"

  attribute {
    name = "sensor_id"
    type = "S"
  }

  attribute {
    name = "measured_at"
    type = "S"
  }

  ttl {
    attribute_name = "expires_at"
    enabled        = true
  }
}

resource "aws_vpc_endpoint" "dynamodb" {
  vpc_id            = aws_vpc.main.id
  service_name      = "com.amazonaws.${var.region}.dynamodb"
  vpc_endpoint_type = "Gateway"
  route_table_ids   = [aws_vpc.main.main_route_table_id]

  tags = { Name = "${var.project}-dynamodb" }
}

resource "aws_vpc_security_group_egress_rule" "lambda_to_dynamodb" {
  security_group_id = aws_security_group.lambda.id
  prefix_list_id    = aws_vpc_endpoint.dynamodb.prefix_list_id
  ip_protocol       = "tcp"
  from_port         = 443
  to_port           = 443
}

data "aws_iam_policy_document" "processor_dynamodb" {
  statement {
    actions   = ["dynamodb:BatchWriteItem", "dynamodb:PutItem"]
    resources = [aws_dynamodb_table.raw.arn]
  }
}

resource "aws_iam_role_policy" "processor_dynamodb" {
  name   = "write-raw-table"
  role   = aws_iam_role.processor.id
  policy = data.aws_iam_policy_document.processor_dynamodb.json
}

data "aws_iam_policy_document" "history_dynamodb" {
  statement {
    actions   = ["dynamodb:Query"]
    resources = [aws_dynamodb_table.raw.arn]
  }
}

resource "aws_iam_role_policy" "history_dynamodb" {
  name   = "query-raw-table"
  role   = aws_iam_role.history.id
  policy = data.aws_iam_policy_document.history_dynamodb.json
}
