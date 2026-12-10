variable "aws_region" {
  description = "AWS region for all resources"
  type        = string
  default     = "eu-north-1"
}

variable "project_name" {
  description = "Prefix used in resource names"
  type        = string
  default     = "track-catalog"
}

variable "image_tag" {
  description = "Tag of the image in ECR that the ECS service runs (later: commit hash)"
  type        = string
  default     = "v1"
}

variable "github_repo" {
  description = "GitHub repository allowed to deploy, in the owner@id/name@id form used in the OIDC subject claim"
  type        = string
  default     = "kpshonyak@102899188/cloud_labs@1454282159"
}
variable "min_tasks" {
  description = "Minimum number of ECS tasks"
  type        = number
  default     = 1
}

variable "max_tasks" {
  description = "Maximum number of ECS tasks (limit: 4)"
  type        = number
  default     = 3

  validation {
    condition     = var.max_tasks <= 4
    error_message = "Lab 2 limits the scaling policy to at most 4 tasks."
  }
}

variable "cpu_target" {
  description = "Target average CPU utilization (%) for target tracking"
  type        = number
  default     = 60
}
variable "cache_enabled" {
  description = "Turn the Redis cache for GET /tracks on or off"
  type        = bool
  default     = true
}

variable "cache_ttl_seconds" {
  description = "How long a cached list of tracks lives in Redis"
  type        = number
  default     = 30
}