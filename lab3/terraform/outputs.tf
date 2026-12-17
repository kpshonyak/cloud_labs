output "ingest_url" {
  description = "Публічна адреса приймача (INGEST_URL для емулятора)"
  value       = "${aws_apigatewayv2_api.main.api_endpoint}/ingest"
}

output "api_key" {
  description = "Ключ для заголовка x-api-key (API_KEY для емулятора)"
  value       = random_password.api_key.result
  sensitive   = true
}

output "queue_url" {
  description = "Адреса черги SQS"
  value       = aws_sqs_queue.measurements.url
}

output "dlq_url" {
  description = "Адреса черги недоставлених повідомлень"
  value       = aws_sqs_queue.measurements_dlq.url
}

output "db_endpoint" {
  description = "Адреса бази (доступна лише зсередини VPC)"
  value       = aws_db_instance.main.endpoint
}

output "api_base_url" {
  value = aws_apigatewayv2_api.main.api_endpoint
}

output "dynamodb_table" {
  value = aws_dynamodb_table.raw.name
}

output "images_bucket" {
  value = aws_s3_bucket.images.bucket
}
