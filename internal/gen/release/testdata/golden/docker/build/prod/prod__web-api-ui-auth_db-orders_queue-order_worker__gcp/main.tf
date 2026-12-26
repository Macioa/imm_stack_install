# prod__web-api-ui-auth_db-orders_queue-order_worker on GCP: written once by immutable -release; only -force overwrites it.
# Images: build each target of prod__web-api-ui-auth_db-orders_queue-order_worker.dockerfile and push it as <component>:${var.image_tag}.
# Each database component is its own managed Postgres server, as in compose.isolated.yaml.

terraform {
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 6.0"
    }
    infisical = {
      source = "infisical/infisical"
    }
    random = {
      source = "hashicorp/random"
    }
  }
}

# Empty: the project of the gcloud credentials (data.google_client_config)
variable "project" {
  type    = string
  default = null
}

variable "region" {
  type    = string
  default = "us-central1"
}

# The VPC the services and Cloud SQL share
variable "network" {
  type    = string
  default = "default"
}

variable "subnetwork" {
  type    = string
  default = "default"
}

# Lets anyone call the web services. Cloud Run refuses calls without a Google login otherwise
variable "public_access" {
  type    = bool
  default = false
}

variable "image_tag" {
  type    = string
  default = "latest"
}

# Overrides every database's password: TF_VAR_db_password, e.g. from infisical run --env=<env> -- terraform apply
variable "db_password" {
  type      = string
  sensitive = true
  default   = null
}

# The containers read every setting from this project
variable "infisical_project_id" {
  type = string
}

variable "infisical_env" {
  type    = string
  default = "prod"
}

variable "infisical_host" {
  type    = string
  default = "https://app.infisical.com"
}

# The containers' machine identity, with read access: TF_VAR_infisical_client_id and _secret
variable "infisical_client_id" {
  type = string
}

variable "infisical_client_secret" {
  type      = string
  sensitive = true
}

provider "infisical" {
  host = var.infisical_host
  # The provider wants some login even when no project id is set and it is never called
  service_token = var.infisical_project_id == "" ? "unused" : null
}

data "infisical_secrets" "app" {
  count        = var.infisical_project_id == "" ? 0 : 1
  env_slug     = var.infisical_env
  workspace_id = var.infisical_project_id
  folder_path  = "/"
}

provider "google" {
  project = var.project
  region  = var.region
}

data "google_client_config" "current" {}

locals {
  project = var.project != null ? var.project : data.google_client_config.current.project
}

locals {
  secrets = try(data.infisical_secrets.app[0].secrets, {})
  db_passwords = {
    my_app_auth_db = coalesce(var.db_password, try(local.secrets["AUTH_DATABASE_PASSWORD"].value, null), random_password.my_app_auth_db.result)
  }
}

resource "random_password" "my_app_auth_db" {
  length  = 32
  special = false
}

resource "google_artifact_registry_repository" "images" {
  repository_id = "prod-my-app-web-api-ui-auth-db-orders-4789b5"
  location      = var.region
  format        = "DOCKER"
}

locals {
  registry = "${var.region}-docker.pkg.dev/${local.project}/${google_artifact_registry_repository.images.repository_id}"
}

data "google_compute_network" "app" {
  name = var.network
}

resource "google_compute_global_address" "sql" {
  name          = "prod-my-app-web-api-ui-auth-db-orders-4789b5-sql"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = data.google_compute_network.app.id
}

resource "google_service_networking_connection" "sql" {
  network                 = data.google_compute_network.app.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.sql.name]
}

# WARNING: my_app_auth_db uses time series, but GCP's managed Postgres has no TimescaleDB: its migration will fail. Point my_app_auth_db at a server with TimescaleDB (Timescale Cloud, or the pg_time_series image on a VM).
resource "google_sql_database_instance" "my_app_auth_db" {
  name                = "prod-my-app-auth-db"
  database_version    = "POSTGRES_17"
  deletion_protection = true
  depends_on          = [google_service_networking_connection.sql]
  settings {
    tier = "db-f1-micro"
    # A private address on the VPC only: the services reach it through Direct VPC egress
    ip_configuration {
      ipv4_enabled    = false
      private_network = data.google_compute_network.app.id
    }
  }
}

resource "google_sql_database" "my_app_auth_db" {
  name     = "my_app_auth_db"
  instance = google_sql_database_instance.my_app_auth_db.name
}

resource "google_sql_user" "my_app_auth_db" {
  name     = "postgres"
  instance = google_sql_database_instance.my_app_auth_db.name
  password = local.db_passwords["my_app_auth_db"]
}

# How the containers reach the databases and queues. Terraform's Infisical login needs write access
# here; a secret of the same name in the project's root wins over these
resource "infisical_secret_folder" "release" {
  name             = "prod-my-app-web-api-ui-auth-db-orders-4789b5"
  environment_slug = var.infisical_env
  project_id       = var.infisical_project_id
  folder_path      = "/"
}

locals {
  release_settings = {
    AUTH_DATABASE_HOST            = google_sql_database_instance.my_app_auth_db.private_ip_address
    AUTH_DATABASE_NAME            = "my_app_auth_db"
    AUTH_DATABASE_USER            = "postgres"
    AUTH_DATABASE_PASSWORD        = local.db_passwords["my_app_auth_db"]
    AUTH_DATABASE_SSL             = "true"
    AUTH_DATABASE_SSL_CA          = google_sql_database_instance.my_app_auth_db.server_ca_cert[0].cert
    AUTH_DATABASE_SSL_VERIFY_HOST = "false"
  }
}

resource "infisical_secret" "release" {
  for_each     = toset(["AUTH_DATABASE_HOST", "AUTH_DATABASE_NAME", "AUTH_DATABASE_USER", "AUTH_DATABASE_PASSWORD", "AUTH_DATABASE_SSL", "AUTH_DATABASE_SSL_CA", "AUTH_DATABASE_SSL_VERIFY_HOST"])
  name         = each.key
  value        = local.release_settings[each.key]
  env_slug     = var.infisical_env
  workspace_id = var.infisical_project_id
  folder_path  = "/${infisical_secret_folder.release.name}"
}

resource "google_cloud_run_v2_service" "web" {
  name     = "prod-my-app-web"
  location = var.region
  template {
    scaling {
      min_instance_count = 1
    }
    containers {
      image = "${local.registry}/web:${var.image_tag}"
      ports {
        container_port = 4000
      }
      env {
        name  = "APP_ENV"
        value = "prod"
      }
      env {
        name  = "INFISICAL_PROJECT_ID"
        value = var.infisical_project_id
      }
      env {
        name  = "INFISICAL_ENV"
        value = var.infisical_env
      }
      env {
        name  = "INFISICAL_SITE_URL"
        value = var.infisical_host
      }
      env {
        name  = "INFISICAL_CLIENT_ID"
        value = var.infisical_client_id
      }
      env {
        name  = "INFISICAL_CLIENT_SECRET"
        value = var.infisical_client_secret
      }
    }
    vpc_access {
      network_interfaces {
        network    = var.network
        subnetwork = var.subnetwork
      }
      egress = "PRIVATE_RANGES_ONLY"
    }
  }
  depends_on = [infisical_secret.release]
}

resource "google_cloud_run_v2_service" "api" {
  name     = "prod-my-app-api"
  location = var.region
  template {
    scaling {
      min_instance_count = 1
    }
    containers {
      image = "${local.registry}/api:${var.image_tag}"
      ports {
        container_port = 4001
      }
      env {
        name  = "APP_ENV"
        value = "prod"
      }
      env {
        name  = "INFISICAL_PROJECT_ID"
        value = var.infisical_project_id
      }
      env {
        name  = "INFISICAL_ENV"
        value = var.infisical_env
      }
      env {
        name  = "INFISICAL_SITE_URL"
        value = var.infisical_host
      }
      env {
        name  = "INFISICAL_CLIENT_ID"
        value = var.infisical_client_id
      }
      env {
        name  = "INFISICAL_CLIENT_SECRET"
        value = var.infisical_client_secret
      }
    }
    vpc_access {
      network_interfaces {
        network    = var.network
        subnetwork = var.subnetwork
      }
      egress = "PRIVATE_RANGES_ONLY"
    }
  }
  depends_on = [infisical_secret.release]
}

resource "google_cloud_run_v2_service" "ui" {
  name     = "prod-my-app-ui"
  location = var.region
  template {
    scaling {
      min_instance_count = 1
    }
    containers {
      image = "${local.registry}/ui:${var.image_tag}"
      ports {
        container_port = 4000
      }
      env {
        name  = "PORT"
        value = "4000"
      }
    }
    vpc_access {
      network_interfaces {
        network    = var.network
        subnetwork = var.subnetwork
      }
      egress = "PRIVATE_RANGES_ONLY"
    }
  }
  depends_on = [infisical_secret.release]
}

resource "google_cloud_run_v2_service" "orders_queue" {
  name     = "prod-my-app-orders-queue"
  location = var.region
  ingress  = "INGRESS_TRAFFIC_INTERNAL_ONLY"
  template {
    scaling {
      min_instance_count = 1
    }
    containers {
      image = "${local.registry}/orders_queue:${var.image_tag}"
      ports {
        container_port = 4000
      }
      env {
        name  = "APP_ENV"
        value = "prod"
      }
      env {
        name  = "INFISICAL_PROJECT_ID"
        value = var.infisical_project_id
      }
      env {
        name  = "INFISICAL_ENV"
        value = var.infisical_env
      }
      env {
        name  = "INFISICAL_SITE_URL"
        value = var.infisical_host
      }
      env {
        name  = "INFISICAL_CLIENT_ID"
        value = var.infisical_client_id
      }
      env {
        name  = "INFISICAL_CLIENT_SECRET"
        value = var.infisical_client_secret
      }
    }
    vpc_access {
      network_interfaces {
        network    = var.network
        subnetwork = var.subnetwork
      }
      egress = "PRIVATE_RANGES_ONLY"
    }
  }
  depends_on = [infisical_secret.release]
}

resource "google_cloud_run_v2_service" "order_worker" {
  name     = "prod-my-app-order-worker"
  location = var.region
  ingress  = "INGRESS_TRAFFIC_INTERNAL_ONLY"
  template {
    scaling {
      min_instance_count = 1
    }
    containers {
      image = "${local.registry}/order_worker:${var.image_tag}"
      ports {
        container_port = 4000
      }
      env {
        name  = "APP_ENV"
        value = "prod"
      }
      env {
        name  = "INFISICAL_PROJECT_ID"
        value = var.infisical_project_id
      }
      env {
        name  = "INFISICAL_ENV"
        value = var.infisical_env
      }
      env {
        name  = "INFISICAL_SITE_URL"
        value = var.infisical_host
      }
      env {
        name  = "INFISICAL_CLIENT_ID"
        value = var.infisical_client_id
      }
      env {
        name  = "INFISICAL_CLIENT_SECRET"
        value = var.infisical_client_secret
      }
    }
    vpc_access {
      network_interfaces {
        network    = var.network
        subnetwork = var.subnetwork
      }
      egress = "PRIVATE_RANGES_ONLY"
    }
  }
  depends_on = [infisical_secret.release]
}

resource "google_cloud_run_v2_service_iam_member" "web_public" {
  count    = var.public_access ? 1 : 0
  name     = google_cloud_run_v2_service.web.name
  location = google_cloud_run_v2_service.web.location
  role     = "roles/run.invoker"
  member   = "allUsers"
}

resource "google_cloud_run_v2_service_iam_member" "api_public" {
  count    = var.public_access ? 1 : 0
  name     = google_cloud_run_v2_service.api.name
  location = google_cloud_run_v2_service.api.location
  role     = "roles/run.invoker"
  member   = "allUsers"
}

resource "google_cloud_run_v2_service_iam_member" "ui_public" {
  count    = var.public_access ? 1 : 0
  name     = google_cloud_run_v2_service.ui.name
  location = google_cloud_run_v2_service.ui.location
  role     = "roles/run.invoker"
  member   = "allUsers"
}
