terraform {
  backend "gcs" {
    bucket = "codeamenity_gke_infra"
    prefix = "gke-infra"
  }
}
