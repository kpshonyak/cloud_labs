resource "aws_sqs_queue" "measurements" {
  name = "${var.project}-measurements"
  visibility_timeout_seconds = 60
  message_retention_seconds = 86400
  receive_wait_time_seconds = 20
  sqs_managed_sse_enabled = true
}
