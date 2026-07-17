output "namespace" {
  description = "Namespace containing the deployment."
  value       = kubernetes_namespace_v1.this.metadata[0].name
}

output "service_name" {
  description = "Cluster-local service name."
  value       = kubernetes_service_v1.gateway.metadata[0].name
}

output "service_url" {
  description = "Cluster-local health endpoint."
  value       = "http://${kubernetes_service_v1.gateway.metadata[0].name}.${kubernetes_namespace_v1.this.metadata[0].name}/v1/health"
}
