# qa__order_worker on AZURE: written once by immutable -release; only -force overwrites it.
# Images: build each target of qa__order_worker.dockerfile and push it as <component>:${var.image_tag}.
# Each database component is its own managed Postgres server, as in compose.isolated.yaml.

terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 4.0"
    }
    infisical = {
      source = "infisical/infisical"
    }
    random = {
      source = "hashicorp/random"
    }
  }
}

variable "subscription_id" {
  type = string
}

variable "location" {
  type    = string
  default = "eastus"
}

variable "ingress_cidrs" {
  type        = list(string)
  description = "CIDR blocks allowed to reach the app containers, e.g. a load balancer's subnet"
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

# Empty: no Infisical, for Terraform or for the containers
variable "infisical_project_id" {
  type    = string
  default = ""
}

variable "infisical_env" {
  type    = string
  default = "qa"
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

locals {
  secrets = try(data.infisical_secrets.app[0].secrets, {})
  db_passwords = {

  }
}

provider "azurerm" {
  features {}
  subscription_id = var.subscription_id
}

resource "azurerm_resource_group" "app" {
  name     = "qa-my-app"
  location = var.location
}

resource "azurerm_container_registry" "app" {
  name                = "qamyapp"
  resource_group_name = azurerm_resource_group.app.name
  location            = azurerm_resource_group.app.location
  sku                 = "Basic"
  admin_enabled       = true
}

resource "azurerm_log_analytics_workspace" "app" {
  name                = "qa-my-app"
  resource_group_name = azurerm_resource_group.app.name
  location            = azurerm_resource_group.app.location
  sku                 = "PerGB2018"
}

# The apps and the databases share one VNet: databases take private addresses only
resource "azurerm_virtual_network" "app" {
  name                = "qa-my-app"
  resource_group_name = azurerm_resource_group.app.name
  location            = azurerm_resource_group.app.location
  address_space       = ["10.0.0.0/16"]
}

resource "azurerm_subnet" "apps" {
  name                 = "apps"
  resource_group_name  = azurerm_resource_group.app.name
  virtual_network_name = azurerm_virtual_network.app.name
  address_prefixes     = ["10.0.0.0/23"]
}

resource "azurerm_subnet" "db" {
  name                 = "db"
  resource_group_name  = azurerm_resource_group.app.name
  virtual_network_name = azurerm_virtual_network.app.name
  address_prefixes     = ["10.0.2.0/24"]
  delegation {
    name = "postgres"
    service_delegation {
      name    = "Microsoft.DBforPostgreSQL/flexibleServers"
      actions = ["Microsoft.Network/virtualNetworks/subnets/join/action"]
    }
  }
}

resource "azurerm_private_dns_zone" "db" {
  name                = "qa-my-app.postgres.database.azure.com"
  resource_group_name = azurerm_resource_group.app.name
}

resource "azurerm_private_dns_zone_virtual_network_link" "db" {
  name                  = "db"
  resource_group_name   = azurerm_resource_group.app.name
  private_dns_zone_name = azurerm_private_dns_zone.db.name
  virtual_network_id    = azurerm_virtual_network.app.id
}

resource "azurerm_container_app_environment" "app" {
  name                       = "qa-my-app"
  resource_group_name        = azurerm_resource_group.app.name
  location                   = azurerm_resource_group.app.location
  log_analytics_workspace_id = azurerm_log_analytics_workspace.app.id
  infrastructure_subnet_id   = azurerm_subnet.apps.id
}

# Made by the release that holds the queue
data "azurerm_servicebus_namespace" "queues" {
  name                = "qa-my-app-${substr(sha1(var.subscription_id), 0, 6)}"
  resource_group_name = azurerm_resource_group.app.name
}

data "azurerm_servicebus_namespace_authorization_rule" "app" {
  name         = "app"
  namespace_id = data.azurerm_servicebus_namespace.queues.id
}

data "azurerm_servicebus_namespace_authorization_rule" "scale" {
  name         = "scale"
  namespace_id = data.azurerm_servicebus_namespace.queues.id
}

# 0: order_worker runs only while its queue has messages
variable "order_worker_min_replicas" {
  type    = number
  default = 0
}

# Copies of order_worker at most. Each works up to the queue's max_concurrency messages at once
variable "order_worker_max_replicas" {
  type    = number
  default = 1
}

resource "azurerm_container_app" "order_worker" {
  name                         = "qa-order-worker"
  container_app_environment_id = azurerm_container_app_environment.app.id
  resource_group_name          = azurerm_resource_group.app.name
  revision_mode                = "Single"
  secret {
    name  = "registry-password"
    value = azurerm_container_registry.app.admin_password
  }
  secret {
    name  = "scale-connection"
    value = data.azurerm_servicebus_namespace_authorization_rule.scale.primary_connection_string
  }
  registry {
    server               = azurerm_container_registry.app.login_server
    username             = azurerm_container_registry.app.admin_username
    password_secret_name = "registry-password"
  }
  template {
    min_replicas = var.order_worker_min_replicas
    max_replicas = var.order_worker_max_replicas
    custom_scale_rule {
      name             = "messages"
      custom_rule_type = "azure-servicebus"
      metadata = {
        namespace    = data.azurerm_servicebus_namespace.queues.name
        queueName    = "qa-orders"
        messageCount = "7"
      }
      authentication {
        secret_name       = "scale-connection"
        trigger_parameter = "connection"
      }
    }
    container {
      name   = "order-worker"
      image  = "${azurerm_container_registry.app.login_server}/order_worker:${var.image_tag}"
      cpu    = 0.5
      memory = "1Gi"
      env {
        name  = "APP_ENV"
        value = "qa"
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
        name  = "QUEUE_NAME_PREFIX"
        value = "qa-"
      }
      env {
        name  = "SERVICE_BUS_CONNECTION_STRING"
        value = data.azurerm_servicebus_namespace_authorization_rule.app.primary_connection_string
      }
    }
  }
}
