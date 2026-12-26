# prod__order_worker on AWS: written once by immutable -release; only -force overwrites it.
# Images: build each target of prod__order_worker.dockerfile and push it as <component>:${var.image_tag}.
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

  }
}

# Components and databases reach each other inside the VPC
resource "aws_security_group" "app" {
  name   = "prod-my-app-order-worker"
  vpc_id = local.vpc_id
  ingress {
    from_port = 0
    to_port   = 0
    protocol  = "-1"
    self      = true
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_db_subnet_group" "app" {
  name       = "prod-my-app-order-worker"
  subnet_ids = local.subnet_ids
}

# How the containers reach the databases and queues. Terraform's Infisical login needs write access
# here; a secret of the same name in the project's root wins over these
resource "infisical_secret_folder" "release" {
  name             = "prod-my-app-order-worker"
  environment_slug = var.infisical_env
  project_id       = var.infisical_project_id
  folder_path      = "/"
}

locals {
  release_settings = {
    QUEUE_NAME_PREFIX = "prod-"
  }
}

resource "infisical_secret" "release" {
  for_each     = toset(["QUEUE_NAME_PREFIX"])
  name         = each.key
  value        = local.release_settings[each.key]
  env_slug     = var.infisical_env
  workspace_id = var.infisical_project_id
  folder_path  = "/${infisical_secret_folder.release.name}"
}

# Seconds a function call may run
variable "function_timeout" {
  type    = number
  default = 60
}

data "aws_sqs_queue" "orders" {
  name = "prod-orders"
}

resource "aws_ecr_repository" "order_worker" {
  name = "prod-my-app-order-worker"
}

resource "aws_iam_role" "order_worker" {
  name = "prod-my-app-order-worker"
  assume_role_policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "lambda.amazonaws.com" } }]
  })
}

# Receive and delete on the queue, and logs
resource "aws_iam_role_policy_attachment" "order_worker_sqs" {
  role       = aws_iam_role.order_worker.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaSQSQueueExecutionRole"
}

resource "aws_cloudwatch_log_group" "order_worker" {
  name              = "/aws/lambda/prod-my-app-order-worker"
  retention_in_days = 14
}

resource "aws_lambda_function" "order_worker" {
  function_name                  = "prod-my-app-order-worker"
  role                           = aws_iam_role.order_worker.arn
  package_type                   = "Image"
  image_uri                      = "${aws_ecr_repository.order_worker.repository_url}:${var.image_tag}"
  timeout                        = var.function_timeout
  memory_size                    = 512
  reserved_concurrent_executions = var.order_worker_max_concurrency
  environment {
    variables = {
      APP_ENV                 = "prod"
      INFISICAL_PROJECT_ID    = var.infisical_project_id
      INFISICAL_ENV           = var.infisical_env
      INFISICAL_SITE_URL      = var.infisical_host
      INFISICAL_CLIENT_ID     = var.infisical_client_id
      INFISICAL_CLIENT_SECRET = var.infisical_client_secret
    }
  }
  depends_on = [aws_cloudwatch_log_group.order_worker, aws_iam_role_policy_attachment.order_worker_sqs, infisical_secret.release]
}

# Failed messages of a batch go back to the queue alone, then to the dead-letter queue
resource "aws_lambda_event_source_mapping" "order_worker" {
  event_source_arn        = data.aws_sqs_queue.orders.arn
  function_name           = aws_lambda_function.order_worker.arn
  batch_size              = var.batch_size
  function_response_types = ["ReportBatchItemFailures"]
}
