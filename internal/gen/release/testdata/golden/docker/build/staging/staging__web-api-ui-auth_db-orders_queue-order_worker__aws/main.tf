# staging__web-api-ui-auth_db-orders_queue-order_worker on AWS: written once by immutable -release; only -force overwrites it.
# Images: build each target of staging__web-api-ui-auth_db-orders_queue-order_worker.dockerfile and push it as <component>:${var.image_tag}.
# Each database component is its own managed Postgres server, as in compose.isolated.yaml.

terraform {
  required_providers {
    aws = {
      source  = "hashicorp/aws"
      version = "~> 5.0"
    }
    infisical = {
      source = "infisical/infisical"
    }
    random = {
      source = "hashicorp/random"
    }
  }
}

variable "region" {
  type    = string
  default = "us-east-1"
}

# Empty: the account's default VPC
variable "vpc_id" {
  type    = string
  default = null
}

# Empty: the subnets of that VPC
variable "subnet_ids" {
  type    = list(string)
  default = null
}

# Public IPs only when the subnets have no NAT and the tasks must pull images themselves
variable "assign_public_ip" {
  type    = bool
  default = false
}

variable "ingress_cidrs" {
  type        = list(string)
  description = "CIDR blocks allowed to reach the web containers, or the load balancer of a public release"
  default     = ["0.0.0.0/0"]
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

provider "aws" {
  region = var.region
}

data "aws_vpc" "default" {
  count   = var.vpc_id == null ? 1 : 0
  default = true
}

data "aws_subnets" "default" {
  count = var.subnet_ids == null ? 1 : 0
  filter {
    name   = "vpc-id"
    values = [local.vpc_id]
  }
}

locals {
  vpc_id     = var.vpc_id != null ? var.vpc_id : data.aws_vpc.default[0].id
  subnet_ids = var.subnet_ids != null ? var.subnet_ids : data.aws_subnets.default[0].ids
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

resource "aws_ecs_cluster" "app" {
  name = "staging-my-app-web-api-ui-auth-db-orde-885f34"
}

resource "aws_iam_role" "task_execution" {
  name = "staging-my-app-web-api-ui-auth-db-orde-885f34-task-execution"
  assume_role_policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "ecs-tasks.amazonaws.com" } }]
  })
}

resource "aws_iam_role_policy_attachment" "task_execution" {
  role       = aws_iam_role.task_execution.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AmazonECSTaskExecutionRolePolicy"
}

# Components and databases reach each other inside the VPC
resource "aws_security_group" "app" {
  name   = "staging-my-app-web-api-ui-auth-db-orde-885f34"
  vpc_id = local.vpc_id
  ingress {
    from_port = 0
    to_port   = 0
    protocol  = "-1"
    self      = true
  }
  ingress {
    from_port   = 4000
    to_port     = 4000
    protocol    = "tcp"
    cidr_blocks = var.ingress_cidrs
  }
  ingress {
    from_port   = 4001
    to_port     = 4001
    protocol    = "tcp"
    cidr_blocks = var.ingress_cidrs
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_db_subnet_group" "app" {
  name       = "staging-my-app-web-api-ui-auth-db-orde-885f34"
  subnet_ids = local.subnet_ids
}

# SECRET_KEY_BASE, when Infisical has none
resource "random_password" "secret_key_base" {
  length  = 64
  special = false
}

# WARNING: my_app_auth_db uses time series, but AWS's managed Postgres has no TimescaleDB: its migration will fail. Point my_app_auth_db at a server with TimescaleDB (Timescale Cloud, or the pg_time_series image on a VM).
resource "aws_db_instance" "my_app_auth_db" {
  identifier                = "staging-my-app-auth-db"
  engine                    = "postgres"
  engine_version            = "17"
  instance_class            = "db.t4g.micro"
  allocated_storage         = 20
  db_name                   = "my_app_auth_db"
  username                  = "postgres"
  password                  = local.db_passwords["my_app_auth_db"]
  db_subnet_group_name      = aws_db_subnet_group.app.name
  vpc_security_group_ids    = [aws_security_group.app.id]
  final_snapshot_identifier = "staging-my-app-auth-db-final"
}

resource "aws_ecr_repository" "web" {
  name = "staging-my-app-web"
}

resource "aws_ecs_task_definition" "web" {
  family                   = "staging-my-app-web"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  container_definitions = jsonencode([
    {
      name         = "web"
      image        = "${aws_ecr_repository.web.repository_url}:${var.image_tag}"
      essential    = true
      portMappings = [{ containerPort = 4000 }]
      environment = [
        { name = "APP_ENV", value = "staging" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret },
        { name = "SECRET_KEY_BASE", value = try(local.secrets["SECRET_KEY_BASE"].value, random_password.secret_key_base.result) },
        { name = "AUTH_DATABASE_HOST", value = aws_db_instance.my_app_auth_db.address },
        { name = "AUTH_DATABASE_NAME", value = "my_app_auth_db" },
        { name = "AUTH_DATABASE_USER", value = "postgres" },
        { name = "AUTH_DATABASE_PASSWORD", value = local.db_passwords["my_app_auth_db"] },
        { name = "AUTH_DATABASE_SSL", value = "true" },
        { name = "AUTH_DATABASE_SSL_CA", value = "/etc/ssl/aws-databases.pem" }
      ]
    }
  ])
}

resource "aws_ecs_service" "web" {
  name            = "staging-my-app-web"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.web.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
}

resource "aws_ecr_repository" "api" {
  name = "staging-my-app-api"
}

resource "aws_ecs_task_definition" "api" {
  family                   = "staging-my-app-api"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  container_definitions = jsonencode([
    {
      name         = "api"
      image        = "${aws_ecr_repository.api.repository_url}:${var.image_tag}"
      essential    = true
      portMappings = [{ containerPort = 4001 }]
      environment = [
        { name = "APP_ENV", value = "staging" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret },
        { name = "SECRET_KEY_BASE", value = try(local.secrets["SECRET_KEY_BASE"].value, random_password.secret_key_base.result) },
        { name = "AUTH_DATABASE_HOST", value = aws_db_instance.my_app_auth_db.address },
        { name = "AUTH_DATABASE_NAME", value = "my_app_auth_db" },
        { name = "AUTH_DATABASE_USER", value = "postgres" },
        { name = "AUTH_DATABASE_PASSWORD", value = local.db_passwords["my_app_auth_db"] },
        { name = "AUTH_DATABASE_SSL", value = "true" },
        { name = "AUTH_DATABASE_SSL_CA", value = "/etc/ssl/aws-databases.pem" }
      ]
    }
  ])
}

resource "aws_ecs_service" "api" {
  name            = "staging-my-app-api"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.api.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
}

resource "aws_ecr_repository" "ui" {
  name = "staging-my-app-ui"
}

resource "aws_ecs_task_definition" "ui" {
  family                   = "staging-my-app-ui"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  container_definitions = jsonencode([
    {
      name         = "ui"
      image        = "${aws_ecr_repository.ui.repository_url}:${var.image_tag}"
      essential    = true
      portMappings = [{ containerPort = 4000 }]
      environment = [
        { name = "PORT", value = "4000" }
      ]
    }
  ])
}

resource "aws_ecs_service" "ui" {
  name            = "staging-my-app-ui"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.ui.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
}

resource "aws_ecr_repository" "orders_queue" {
  name = "staging-my-app-orders-queue"
}

resource "aws_ecs_task_definition" "orders_queue" {
  family                   = "staging-my-app-orders-queue"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  container_definitions = jsonencode([
    {
      name      = "orders_queue"
      image     = "${aws_ecr_repository.orders_queue.repository_url}:${var.image_tag}"
      essential = true
      environment = [
        { name = "APP_ENV", value = "staging" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret },
        { name = "AUTH_DATABASE_HOST", value = aws_db_instance.my_app_auth_db.address },
        { name = "AUTH_DATABASE_NAME", value = "my_app_auth_db" },
        { name = "AUTH_DATABASE_USER", value = "postgres" },
        { name = "AUTH_DATABASE_PASSWORD", value = local.db_passwords["my_app_auth_db"] },
        { name = "AUTH_DATABASE_SSL", value = "true" },
        { name = "AUTH_DATABASE_SSL_CA", value = "/etc/ssl/aws-databases.pem" }
      ]
    }
  ])
}

resource "aws_ecs_service" "orders_queue" {
  name            = "staging-my-app-orders-queue"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.orders_queue.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
}

resource "aws_ecr_repository" "order_worker" {
  name = "staging-my-app-order-worker"
}

resource "aws_ecs_task_definition" "order_worker" {
  family                   = "staging-my-app-order-worker"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  container_definitions = jsonencode([
    {
      name      = "order_worker"
      image     = "${aws_ecr_repository.order_worker.repository_url}:${var.image_tag}"
      essential = true
      environment = [
        { name = "APP_ENV", value = "staging" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret },
        { name = "AUTH_DATABASE_HOST", value = aws_db_instance.my_app_auth_db.address },
        { name = "AUTH_DATABASE_NAME", value = "my_app_auth_db" },
        { name = "AUTH_DATABASE_USER", value = "postgres" },
        { name = "AUTH_DATABASE_PASSWORD", value = local.db_passwords["my_app_auth_db"] },
        { name = "AUTH_DATABASE_SSL", value = "true" },
        { name = "AUTH_DATABASE_SSL_CA", value = "/etc/ssl/aws-databases.pem" }
      ]
    }
  ])
}

resource "aws_ecs_service" "order_worker" {
  name            = "staging-my-app-order-worker"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.order_worker.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
}
