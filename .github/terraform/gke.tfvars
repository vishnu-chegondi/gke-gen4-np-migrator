project_id = "stray-development"
name       = "stray-development-gke-cluster"
region     = "us-central1"
zones      = ["us-central1-b", "us-central1-c"]

helm_release_name  = "nginx"
helm_repository    = "https://charts.bitnami.com/bitnami"
helm_chart         = "nginx"
helm_chart_version = "18.2.0"
helm_namespace     = "web"

helm_values = {
  replicaCount = 2

  # Bitnami moved its free, older images to the bitnamilegacy Docker Hub org.
  global = {
    security = {
      allowInsecureImages = true
    }
  }
  image = {
    repository = "bitnamilegacy/nginx"
  }
  service = {
    type = "ClusterIP"
  }
}
