locals {
  app_name = "agentops"
  labels = {
    app = local.app_name
  }
}

resource "kubernetes_namespace_v1" "this" {
  metadata {
    name = var.namespace
  }
}

resource "kubernetes_service_account_v1" "gateway" {
  metadata {
    name      = local.app_name
    namespace = kubernetes_namespace_v1.this.metadata[0].name
    labels    = local.labels
  }
}

resource "kubernetes_cluster_role_v1" "gateway" {
  metadata {
    name   = local.app_name
    labels = local.labels
  }

  rule {
    api_groups = ["", "apps", "batch"]
    resources = [
      "pods",
      "deployments",
      "replicasets",
      "statefulsets",
      "daemonsets",
      "services",
      "configmaps",
      "events",
    ]
    verbs = ["get", "list", "watch"]
  }

  rule {
    api_groups = [""]
    resources  = ["pods/log"]
    verbs      = ["get"]
  }

  rule {
    api_groups = ["", "apps"]
    resources  = ["deployments", "configmaps"]
    verbs      = ["create", "update", "patch"]
  }
}

resource "kubernetes_cluster_role_binding_v1" "gateway" {
  metadata {
    name   = local.app_name
    labels = local.labels
  }

  subject {
    kind      = "ServiceAccount"
    name      = kubernetes_service_account_v1.gateway.metadata[0].name
    namespace = kubernetes_namespace_v1.this.metadata[0].name
  }

  role_ref {
    api_group = "rbac.authorization.k8s.io"
    kind      = "ClusterRole"
    name      = kubernetes_cluster_role_v1.gateway.metadata[0].name
  }
}

resource "kubernetes_config_map_v1" "policy" {
  metadata {
    name      = "${local.app_name}-policy"
    namespace = kubernetes_namespace_v1.this.metadata[0].name
    labels    = local.labels
  }

  data = {
    "policy.yaml" = file("${path.module}/../configs/policy.yaml")
  }
}

resource "kubernetes_deployment_v1" "gateway" {
  metadata {
    name      = local.app_name
    namespace = kubernetes_namespace_v1.this.metadata[0].name
    labels    = local.labels
  }

  spec {
    replicas = var.replicas

    selector {
      match_labels = local.labels
    }

    strategy {
      type = "RollingUpdate"

      rolling_update {
        max_surge       = "1"
        max_unavailable = "0"
      }
    }

    template {
      metadata {
        labels = local.labels
        annotations = {
          "prometheus.io/port"   = "8080"
          "prometheus.io/scrape" = "true"
        }
      }

      spec {
        service_account_name = kubernetes_service_account_v1.gateway.metadata[0].name

        security_context {
          run_as_non_root = true
          run_as_user     = 65534
        }

        container {
          name              = "gateway"
          image             = var.image
          image_pull_policy = "Always"

          port {
            name           = "http"
            container_port = 8080
          }

          env {
            name  = "PORT"
            value = "8080"
          }

          env {
            name  = "POLICY_FILE"
            value = "/configs/policy.yaml"
          }

          env {
            name = "K8S_NAMESPACE"

            value_from {
              field_ref {
                field_path = "metadata.namespace"
              }
            }
          }

          dynamic "env" {
            for_each = var.otel_endpoint == "" ? [] : [var.otel_endpoint]
            content {
              name  = "OTEL_EXPORTER_OTLP_ENDPOINT"
              value = env.value
            }
          }

          volume_mount {
            name       = "policy"
            mount_path = "/configs"
            read_only  = true
          }

          readiness_probe {
            initial_delay_seconds = 5
            period_seconds        = 10

            http_get {
              path = "/v1/health"
              port = 8080
            }
          }

          liveness_probe {
            initial_delay_seconds = 15
            period_seconds        = 30

            http_get {
              path = "/v1/health"
              port = 8080
            }
          }

          resources {
            requests = {
              cpu    = "100m"
              memory = "64Mi"
            }
            limits = {
              cpu    = "500m"
              memory = "256Mi"
            }
          }
        }

        volume {
          name = "policy"

          config_map {
            name = kubernetes_config_map_v1.policy.metadata[0].name
          }
        }
      }
    }
  }
}

resource "kubernetes_service_v1" "gateway" {
  metadata {
    name      = local.app_name
    namespace = kubernetes_namespace_v1.this.metadata[0].name
    labels    = local.labels
  }

  spec {
    selector = local.labels
    type     = "ClusterIP"

    port {
      name        = "http"
      port        = 80
      target_port = 8080
    }
  }
}
