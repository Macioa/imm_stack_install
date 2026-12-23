# prod__web-api-ui-auth_db-orders_queue-order_worker on AZURE: written once by immutable -release, never overwritten.
# Images: build each target of prod__web-api-ui-auth_db-orders_queue-order_worker.dockerfile and push it as <component>:${var.image_tag}.
# Each database component is its own managed Postgres server, as in compose.isolated.yaml.

terraform {
  required_providers {
    azurerm = {
      source  = "hashicorp/azurerm"
      version = "~> 4.0"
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

variable "db_password" {
  type      = string
  sensitive = true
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

locals {
  db_passwords = { "my_app_auth_db" = var.db_password }
}

provider "azurerm" {
  features {}
  subscription_id = var.subscription_id
}

resource "azurerm_resource_group" "app" {
  name     = "prod-my-app"
  location = var.location
}

resource "azurerm_container_registry" "app" {
  name                = "prodmyapp"
  resource_group_name = azurerm_resource_group.app.name
  location            = azurerm_resource_group.app.location
  sku                 = "Basic"
  admin_enabled       = true
}

resource "azurerm_log_analytics_workspace" "app" {
  name                = "prod-my-app"
  resource_group_name = azurerm_resource_group.app.name
  location            = azurerm_resource_group.app.location
  sku                 = "PerGB2018"
}

# The apps and the databases share one VNet: databases take private addresses only
resource "azurerm_virtual_network" "app" {
  name                = "prod-my-app"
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
  name                = "prod-my-app.postgres.database.azure.com"
  resource_group_name = azurerm_resource_group.app.name
}

resource "azurerm_private_dns_zone_virtual_network_link" "db" {
  name                  = "db"
  resource_group_name   = azurerm_resource_group.app.name
  private_dns_zone_name = azurerm_private_dns_zone.db.name
  virtual_network_id    = azurerm_virtual_network.app.id
}

resource "azurerm_container_app_environment" "app" {
  name                       = "prod-my-app"
  resource_group_name        = azurerm_resource_group.app.name
  location                   = azurerm_resource_group.app.location
  log_analytics_workspace_id = azurerm_log_analytics_workspace.app.id
  infrastructure_subnet_id   = azurerm_subnet.apps.id
}

resource "azurerm_postgresql_flexible_server" "my_app_auth_db" {
  name                   = "prod-my-app-auth-db"
  resource_group_name    = azurerm_resource_group.app.name
  location               = azurerm_resource_group.app.location
  version                = "16"
  sku_name               = "B_Standard_B1ms"
  storage_mb             = 32768
  administrator_login    = "postgres"
  administrator_password = var.db_password
  # Reached only from the VNet the apps run in: no public endpoint, no firewall rules
  delegated_subnet_id           = azurerm_subnet.db.id
  private_dns_zone_id           = azurerm_private_dns_zone.db.id
  public_network_access_enabled = false
  depends_on                    = [azurerm_private_dns_zone_virtual_network_link.db]
}

resource "azurerm_postgresql_flexible_server_database" "my_app_auth_db" {
  name      = "my_app_auth_db"
  server_id = azurerm_postgresql_flexible_server.my_app_auth_db.id
}

resource "azurerm_postgresql_flexible_server_configuration" "my_app_auth_db_extensions" {
  name      = "azure.extensions"
  server_id = azurerm_postgresql_flexible_server.my_app_auth_db.id
  value     = "VECTOR,TIMESCALEDB"
}

resource "azurerm_postgresql_flexible_server_configuration" "my_app_auth_db_preload" {
  name      = "shared_preload_libraries"
  server_id = azurerm_postgresql_flexible_server.my_app_auth_db.id
  value     = "timescaledb"
}

resource "azurerm_container_app" "web" {
  name                         = "prod-web"
  container_app_environment_id = azurerm_container_app_environment.app.id
  resource_group_name          = azurerm_resource_group.app.name
  revision_mode                = "Single"
  secret {
    name  = "registry-password"
    value = azurerm_container_registry.app.admin_password
  }
  registry {
    server               = azurerm_container_registry.app.login_server
    username             = azurerm_container_registry.app.admin_username
    password_secret_name = "registry-password"
  }
  template {
    min_replicas = 1
    container {
      name   = "web"
      image  = "${azurerm_container_registry.app.login_server}/web:${var.image_tag}"
      cpu    = 0.5
      memory = "1Gi"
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
  }
  ingress {
    external_enabled = true
    target_port      = 4000
    dynamic "ip_security_restriction" {
      for_each = var.ingress_cidrs
      content {
        name             = "allow-${ip_security_restriction.key}"
        action           = "Allow"
        ip_address_range = ip_security_restriction.value
      }
    }
    traffic_weight {
      percentage      = 100
      latest_revision = true
    }
  }
}

resource "azurerm_container_app" "api" {
  name                         = "prod-api"
  container_app_environment_id = azurerm_container_app_environment.app.id
  resource_group_name          = azurerm_resource_group.app.name
  revision_mode                = "Single"
  secret {
    name  = "registry-password"
    value = azurerm_container_registry.app.admin_password
  }
  registry {
    server               = azurerm_container_registry.app.login_server
    username             = azurerm_container_registry.app.admin_username
    password_secret_name = "registry-password"
  }
  template {
    min_replicas = 1
    container {
      name   = "api"
      image  = "${azurerm_container_registry.app.login_server}/api:${var.image_tag}"
      cpu    = 0.5
      memory = "1Gi"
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
  }
  ingress {
    external_enabled = true
    target_port      = 4001
    dynamic "ip_security_restriction" {
      for_each = var.ingress_cidrs
      content {
        name             = "allow-${ip_security_restriction.key}"
        action           = "Allow"
        ip_address_range = ip_security_restriction.value
      }
    }
    traffic_weight {
      percentage      = 100
      latest_revision = true
    }
  }
}

resource "azurerm_container_app" "ui" {
  name                         = "prod-ui"
  container_app_environment_id = azurerm_container_app_environment.app.id
  resource_group_name          = azurerm_resource_group.app.name
  revision_mode                = "Single"
  secret {
    name  = "registry-password"
    value = azurerm_container_registry.app.admin_password
  }
  registry {
    server               = azurerm_container_registry.app.login_server
    username             = azurerm_container_registry.app.admin_username
    password_secret_name = "registry-password"
  }
  template {
    min_replicas = 1
    container {
      name   = "ui"
      image  = "${azurerm_container_registry.app.login_server}/ui:${var.image_tag}"
      cpu    = 0.5
      memory = "1Gi"
      env {
        name  = "PORT"
        value = "4000"
      }
    }
  }
  ingress {
    external_enabled = true
    target_port      = 4000
    dynamic "ip_security_restriction" {
      for_each = var.ingress_cidrs
      content {
        name             = "allow-${ip_security_restriction.key}"
        action           = "Allow"
        ip_address_range = ip_security_restriction.value
      }
    }
    traffic_weight {
      percentage      = 100
      latest_revision = true
    }
  }
}

resource "azurerm_container_app" "orders_queue" {
  name                         = "prod-orders-queue"
  container_app_environment_id = azurerm_container_app_environment.app.id
  resource_group_name          = azurerm_resource_group.app.name
  revision_mode                = "Single"
  secret {
    name  = "registry-password"
    value = azurerm_container_registry.app.admin_password
  }
  registry {
    server               = azurerm_container_registry.app.login_server
    username             = azurerm_container_registry.app.admin_username
    password_secret_name = "registry-password"
  }
  template {
    min_replicas = 1
    container {
      name   = "orders-queue"
      image  = "${azurerm_container_registry.app.login_server}/orders_queue:${var.image_tag}"
      cpu    = 0.5
      memory = "1Gi"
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
  }
  ingress {
    external_enabled = true
    target_port      = 4000
    dynamic "ip_security_restriction" {
      for_each = var.ingress_cidrs
      content {
        name             = "allow-${ip_security_restriction.key}"
        action           = "Allow"
        ip_address_range = ip_security_restriction.value
      }
    }
    traffic_weight {
      percentage      = 100
      latest_revision = true
    }
  }
}

resource "azurerm_container_app" "order_worker" {
  name                         = "prod-order-worker"
  container_app_environment_id = azurerm_container_app_environment.app.id
  resource_group_name          = azurerm_resource_group.app.name
  revision_mode                = "Single"
  secret {
    name  = "registry-password"
    value = azurerm_container_registry.app.admin_password
  }
  registry {
    server               = azurerm_container_registry.app.login_server
    username             = azurerm_container_registry.app.admin_username
    password_secret_name = "registry-password"
  }
  template {
    min_replicas = 1
    container {
      name   = "order-worker"
      image  = "${azurerm_container_registry.app.login_server}/order_worker:${var.image_tag}"
      cpu    = 0.5
      memory = "1Gi"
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
  }
  ingress {
    external_enabled = true
    target_port      = 4000
    dynamic "ip_security_restriction" {
      for_each = var.ingress_cidrs
      content {
        name             = "allow-${ip_security_restriction.key}"
        action           = "Allow"
        ip_address_range = ip_security_restriction.value
      }
    }
    traffic_weight {
      percentage      = 100
      latest_revision = true
    }
  }
}

# Prod containers read only Infisical: add these to its prod environment, with DATABASE_PASSWORD
# set to TF_VAR_db_password, then restart them
output "infisical_secrets_to_add" {
  value = {
    AUTH_DATABASE_HOST = azurerm_postgresql_flexible_server.my_app_auth_db.fqdn
    AUTH_DATABASE_NAME = "my_app_auth_db"
    AUTH_DATABASE_USER = "postgres"
    AUTH_DATABASE_SSL  = "true"
  }
}
