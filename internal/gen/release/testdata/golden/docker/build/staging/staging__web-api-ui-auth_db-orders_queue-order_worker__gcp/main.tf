# staging__web-api-ui-auth_db-orders_queue-order_worker on GCP: written once by immutable -release; only -force overwrites it.
# Images: build each target of staging__web-api-ui-auth_db-orders_queue-order_worker.dockerfile and push it as <component>:${var.image_tag}.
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

# Messages per function call
variable "batch_size" {
  type    = number
  default = 1
}

# Concurrent order_worker calls at most (the queue's max_concurrency)
variable "order_worker_max_concurrency" {
  type    = number
  default = 7
}

# Empty: no Infisical, for Terraform or for the containers
variable "infisical_project_id" {
  type    = string
  default = ""
}

variable "infisical_env" {
  type    = string
  default = "staging"
}

variable "infisical_host" {
  type    = string
  default = "https://app.infisical.com"
}

# The containers' machine identity, with read access: TF_VAR_infisical_client_id and _secret
variable "infisical_client_id" {
  type    = string
  default = ""
}

variable "infisical_client_secret" {
  type      = string
  sensitive = true
  default   = ""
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
  repository_id = "staging-my-app-web-api-ui-auth-db-orde-885f34"
  location      = var.region
  format        = "DOCKER"
}

locals {
  registry = "${var.region}-docker.pkg.dev/${local.project}/${google_artifact_registry_repository.images.repository_id}"
}

data "google_compute_network" "app" {
  name = var.network
}

# SECRET_KEY_BASE, when Infisical has none
resource "random_password" "secret_key_base" {
  length  = 64
  special = false
}

resource "google_compute_global_address" "sql" {
  name          = "staging-my-app-web-api-ui-auth-db-orde-885f34-sql"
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
  name                = "staging-my-app-auth-db"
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

resource "google_cloud_run_v2_service" "web" {
  name     = "staging-my-app-web"
  location = var.region
  template {
    service_account = google_service_account.web_sa.email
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
        value = "staging"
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
      env {
        name  = "SECRET_KEY_BASE"
        value = try(local.secrets["SECRET_KEY_BASE"].value, random_password.secret_key_base.result)
      }
      env {
        name  = "AUTH_DATABASE_HOST"
        value = google_sql_database_instance.my_app_auth_db.private_ip_address
      }
      env {
        name  = "AUTH_DATABASE_NAME"
        value = "my_app_auth_db"
      }
      env {
        name  = "AUTH_DATABASE_USER"
        value = "postgres"
      }
      env {
        name  = "AUTH_DATABASE_PASSWORD"
        value = local.db_passwords["my_app_auth_db"]
      }
      env {
        name  = "AUTH_DATABASE_SSL"
        value = "true"
      }
      env {
        name  = "AUTH_DATABASE_SSL_CA"
        value = google_sql_database_instance.my_app_auth_db.server_ca_cert[0].cert
      }
      env {
        name  = "AUTH_DATABASE_SSL_VERIFY_HOST"
        value = "false"
      }
      env {
        name  = "QUEUE_NAME_PREFIX"
        value = "staging-"
      }
      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = local.project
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
}

resource "google_cloud_run_v2_service" "api" {
  name     = "staging-my-app-api"
  location = var.region
  template {
    service_account = google_service_account.api_sa.email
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
        value = "staging"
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
      env {
        name  = "SECRET_KEY_BASE"
        value = try(local.secrets["SECRET_KEY_BASE"].value, random_password.secret_key_base.result)
      }
      env {
        name  = "AUTH_DATABASE_HOST"
        value = google_sql_database_instance.my_app_auth_db.private_ip_address
      }
      env {
        name  = "AUTH_DATABASE_NAME"
        value = "my_app_auth_db"
      }
      env {
        name  = "AUTH_DATABASE_USER"
        value = "postgres"
      }
      env {
        name  = "AUTH_DATABASE_PASSWORD"
        value = local.db_passwords["my_app_auth_db"]
      }
      env {
        name  = "AUTH_DATABASE_SSL"
        value = "true"
      }
      env {
        name  = "AUTH_DATABASE_SSL_CA"
        value = google_sql_database_instance.my_app_auth_db.server_ca_cert[0].cert
      }
      env {
        name  = "AUTH_DATABASE_SSL_VERIFY_HOST"
        value = "false"
      }
      env {
        name  = "QUEUE_NAME_PREFIX"
        value = "staging-"
      }
      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = local.project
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
}

resource "google_cloud_run_v2_service" "ui" {
  name     = "staging-my-app-ui"
  location = var.region
  template {
    service_account = google_service_account.ui_sa.email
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
}

resource "google_cloud_run_v2_service" "orders_queue" {
  name     = "staging-my-app-orders-queue"
  location = var.region
  ingress  = "INGRESS_TRAFFIC_INTERNAL_ONLY"
  template {
    service_account = google_service_account.orders_queue_sa.email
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
        value = "staging"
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
      env {
        name  = "AUTH_DATABASE_HOST"
        value = google_sql_database_instance.my_app_auth_db.private_ip_address
      }
      env {
        name  = "AUTH_DATABASE_NAME"
        value = "my_app_auth_db"
      }
      env {
        name  = "AUTH_DATABASE_USER"
        value = "postgres"
      }
      env {
        name  = "AUTH_DATABASE_PASSWORD"
        value = local.db_passwords["my_app_auth_db"]
      }
      env {
        name  = "AUTH_DATABASE_SSL"
        value = "true"
      }
      env {
        name  = "AUTH_DATABASE_SSL_CA"
        value = google_sql_database_instance.my_app_auth_db.server_ca_cert[0].cert
      }
      env {
        name  = "AUTH_DATABASE_SSL_VERIFY_HOST"
        value = "false"
      }
      env {
        name  = "QUEUE_NAME_PREFIX"
        value = "staging-"
      }
      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = local.project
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

resource "google_project_service" "apis" {
  for_each           = toset(["run.googleapis.com", "pubsub.googleapis.com", "iam.googleapis.com", "sqladmin.googleapis.com", "servicenetworking.googleapis.com", "artifactregistry.googleapis.com"])
  service            = each.value
  disable_on_destroy = false
}

data "google_project" "current" {
  project_id = local.project
}

locals {
  pubsub_agent = "serviceAccount:service-${data.google_project.current.number}@gcp-sa-pubsub.iam.gserviceaccount.com"
}

# Named as imm_queue finds it
resource "google_pubsub_topic" "orders" {
  name       = "staging-orders"
  depends_on = [google_project_service.apis]
}

resource "google_pubsub_topic" "orders_dlq" {
  name       = "staging-orders-dlq"
  depends_on = [google_project_service.apis]
}

# Holds dead letters until someone reads them: a topic without a subscription drops them
resource "google_pubsub_subscription" "orders_dlq" {
  name                       = "staging-orders-dlq"
  topic                      = google_pubsub_topic.orders_dlq.id
  message_retention_duration = "604800s"
  expiration_policy {
    ttl = ""
  }
}

resource "google_service_account" "web_sa" {
  account_id = "staging-web"
}

resource "google_service_account" "api_sa" {
  account_id = "staging-api"
}

resource "google_service_account" "ui_sa" {
  account_id = "staging-ui"
}

resource "google_service_account" "orders_queue_sa" {
  account_id = "staging-orders-queue"
}

resource "google_pubsub_topic_iam_member" "orders_web_publish" {
  topic  = google_pubsub_topic.orders.name
  role   = "roles/pubsub.publisher"
  member = "serviceAccount:${google_service_account.web_sa.email}"
}

resource "google_pubsub_topic_iam_member" "orders_api_publish" {
  topic  = google_pubsub_topic.orders.name
  role   = "roles/pubsub.publisher"
  member = "serviceAccount:${google_service_account.api_sa.email}"
}

resource "google_pubsub_topic_iam_member" "orders_ui_publish" {
  topic  = google_pubsub_topic.orders.name
  role   = "roles/pubsub.publisher"
  member = "serviceAccount:${google_service_account.ui_sa.email}"
}

resource "google_pubsub_topic_iam_member" "orders_orders_queue_publish" {
  topic  = google_pubsub_topic.orders.name
  role   = "roles/pubsub.publisher"
  member = "serviceAccount:${google_service_account.orders_queue_sa.email}"
}

resource "google_service_account" "order_worker_sa" {
  account_id = "staging-order-worker"
}

resource "google_service_account" "order_worker_push" {
  account_id = "staging-order-worker-push"
}

resource "google_cloud_run_v2_service" "order_worker" {
  name       = "staging-my-app-order-worker"
  location   = var.region
  ingress    = "INGRESS_TRAFFIC_INTERNAL_ONLY"
  depends_on = [google_project_service.apis]
  template {
    service_account = google_service_account.order_worker_sa.email
    scaling {
      min_instance_count = 0
      max_instance_count = var.order_worker_max_concurrency
    }
    containers {
      image = "${local.registry}/order_worker:${var.image_tag}"
      ports {
        container_port = 4000
      }
      startup_probe {
        http_get {
          path = "/healthz"
        }
      }
      env {
        name  = "APP_ENV"
        value = "staging"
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
      env {
        name  = "AUTH_DATABASE_HOST"
        value = google_sql_database_instance.my_app_auth_db.private_ip_address
      }
      env {
        name  = "AUTH_DATABASE_NAME"
        value = "my_app_auth_db"
      }
      env {
        name  = "AUTH_DATABASE_USER"
        value = "postgres"
      }
      env {
        name  = "AUTH_DATABASE_PASSWORD"
        value = local.db_passwords["my_app_auth_db"]
      }
      env {
        name  = "AUTH_DATABASE_SSL"
        value = "true"
      }
      env {
        name  = "AUTH_DATABASE_SSL_CA"
        value = google_sql_database_instance.my_app_auth_db.server_ca_cert[0].cert
      }
      env {
        name  = "AUTH_DATABASE_SSL_VERIFY_HOST"
        value = "false"
      }
      env {
        name  = "QUEUE_NAME_PREFIX"
        value = "staging-"
      }
      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = local.project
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
}

resource "google_cloud_run_v2_service_iam_member" "order_worker_invoker" {
  name     = google_cloud_run_v2_service.order_worker.name
  location = google_cloud_run_v2_service.order_worker.location
  role     = "roles/run.invoker"
  member   = "serviceAccount:${google_service_account.order_worker_push.email}"
}

# Pub/Sub signs each push with the push account's token
resource "google_service_account_iam_member" "order_worker_push_token" {
  service_account_id = google_service_account.order_worker_push.name
  role               = "roles/iam.serviceAccountTokenCreator"
  member             = local.pubsub_agent
}

resource "google_pubsub_subscription" "order_worker" {
  name                 = "staging-orders"
  topic                = google_pubsub_topic.orders.id
  ack_deadline_seconds = 600
  push_config {
    push_endpoint = google_cloud_run_v2_service.order_worker.uri
    oidc_token {
      service_account_email = google_service_account.order_worker_push.email
    }
  }
  dead_letter_policy {
    dead_letter_topic     = google_pubsub_topic.orders_dlq.id
    max_delivery_attempts = 5
  }
}

resource "google_pubsub_subscription_iam_member" "order_worker_consume" {
  subscription = google_pubsub_subscription.order_worker.name
  role         = "roles/pubsub.subscriber"
  member       = "serviceAccount:${google_service_account.order_worker_sa.email}"
}

# Pub/Sub moves failed messages: it publishes to the dead-letter topic and acks here
resource "google_pubsub_subscription_iam_member" "order_worker_dlq_ack" {
  subscription = google_pubsub_subscription.order_worker.name
  role         = "roles/pubsub.subscriber"
  member       = local.pubsub_agent
}

resource "google_pubsub_topic_iam_member" "order_worker_dlq_publish" {
  topic  = google_pubsub_topic.orders_dlq.name
  role   = "roles/pubsub.publisher"
  member = local.pubsub_agent
}
