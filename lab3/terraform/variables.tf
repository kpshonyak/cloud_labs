variable "region" {
  description = "AWS region"
  type        = string
  default     = "eu-north-1"
}

variable "project" {
  description = "Префікс імен усіх ресурсів лаби 3"
  type        = string
  default     = "lab3-iot"
}

variable "log_retention_days" {
  description = "Скільки днів зберігати журнали функцій"
  type        = number
  default     = 7
}

variable "db_instance_class" {
  description = "Клас інстансу RDS "
  type        = string
  default     = "db.t4g.micro"
}
