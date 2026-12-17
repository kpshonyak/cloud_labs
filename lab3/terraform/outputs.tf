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
