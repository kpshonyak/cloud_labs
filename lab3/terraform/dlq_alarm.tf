variable "alert_email" {
  type    = string
  default = ""
}

resource "aws_sns_topic" "dlq_alerts" {
  name = "${var.project}-dlq-alerts"
}

resource "aws_sns_topic_subscription" "dlq_email" {
  count     = var.alert_email == "" ? 0 : 1
  topic_arn = aws_sns_topic.dlq_alerts.arn
  protocol  = "email"
  endpoint  = var.alert_email
}

resource "aws_cloudwatch_metric_alarm" "dlq_not_empty" {
  alarm_name          = "${var.project}-dlq-not-empty"
  alarm_description   = "Messages in ${aws_sqs_queue.measurements_dlq.name} need manual review (see lab3/docs/DLQ.md)"
  namespace           = "AWS/SQS"
  metric_name         = "ApproximateNumberOfMessagesVisible"
  dimensions          = { QueueName = aws_sqs_queue.measurements_dlq.name }
  statistic           = "Maximum"
  period              = 60
  evaluation_periods  = 1
  threshold           = 0
  comparison_operator = "GreaterThanThreshold"
  treat_missing_data  = "notBreaching"
  alarm_actions       = [aws_sns_topic.dlq_alerts.arn]
  ok_actions          = [aws_sns_topic.dlq_alerts.arn]
}
