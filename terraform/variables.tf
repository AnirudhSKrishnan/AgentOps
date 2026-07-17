variable "kubeconfig_path" {
  description = "Path to the kubeconfig file used to reach the cluster."
  type        = string
  default     = "~/.kube/config"
}

variable "kube_context" {
  description = "Kubeconfig context to use. The active context is used when unset."
  type        = string
  default     = null
  nullable    = true
}

variable "namespace" {
  description = "Namespace for the gateway resources."
  type        = string
  default     = "agentops"
}

variable "image" {
  description = "Container image to deploy."
  type        = string
  default     = "ghcr.io/anirudhskrishnan/agentops:latest"
}

variable "replicas" {
  description = "Number of gateway replicas."
  type        = number
  default     = 2

  validation {
    condition     = var.replicas >= 1
    error_message = "replicas must be at least 1."
  }
}

variable "otel_endpoint" {
  description = "Optional OpenTelemetry HTTP collector endpoint."
  type        = string
  default     = ""
}
