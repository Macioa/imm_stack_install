# prod__web-api-ui-auth_db-orders_queue-order_worker on AWS: written once by immutable -release; only -force overwrites it.
# Images: build each target of prod__web-api-ui-auth_db-orders_queue-order_worker.dockerfile and push it as <component>:${var.image_tag}.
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
    my_app_auth_db = coalesce(var.db_password, try(local.secrets["AUTH_DATABASE_PASSWORD"].value, null), random_password.my_app_auth_db.result)
  }
}

resource "random_password" "my_app_auth_db" {
  length  = 32
  special = false
}

resource "aws_ecs_cluster" "app" {
  name = "prod-my-app-web-api-ui-auth-db-orders-4789b5"
}

resource "aws_iam_role" "task_execution" {
  name = "prod-my-app-web-api-ui-auth-db-orders-4789b5-task-execution"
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
  name   = "prod-my-app-web-api-ui-auth-db-orders-4789b5"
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
  name       = "prod-my-app-web-api-ui-auth-db-orders-4789b5"
  subnet_ids = local.subnet_ids
}

# WARNING: my_app_auth_db uses time series, but AWS's managed Postgres has no TimescaleDB: its migration will fail. Point my_app_auth_db at a server with TimescaleDB (Timescale Cloud, or the pg_time_series image on a VM).
resource "aws_db_instance" "my_app_auth_db" {
  identifier                = "prod-my-app-auth-db"
  engine                    = "postgres"
  engine_version            = "17"
  instance_class            = "db.t4g.micro"
  allocated_storage         = 20
  db_name                   = "my_app_auth_db"
  username                  = "postgres"
  password                  = local.db_passwords["my_app_auth_db"]
  db_subnet_group_name      = aws_db_subnet_group.app.name
  vpc_security_group_ids    = [aws_security_group.app.id]
  final_snapshot_identifier = "prod-my-app-auth-db-final"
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
    AUTH_DATABASE_HOST     = var.db_proxy ? aws_db_proxy.my_app_auth_db[0].endpoint : aws_db_instance.my_app_auth_db.address
    AUTH_DATABASE_NAME     = "my_app_auth_db"
    AUTH_DATABASE_USER     = "postgres"
    AUTH_DATABASE_PASSWORD = local.db_passwords["my_app_auth_db"]
    AUTH_DATABASE_SSL      = "true"
    AUTH_DATABASE_SSL_CA   = "/etc/ssl/aws-databases.pem"
    QUEUE_NAME_PREFIX      = "prod-"
  }
}

resource "infisical_secret" "release" {
  for_each     = toset(["AUTH_DATABASE_HOST", "AUTH_DATABASE_NAME", "AUTH_DATABASE_USER", "AUTH_DATABASE_PASSWORD", "AUTH_DATABASE_SSL", "AUTH_DATABASE_SSL_CA", "QUEUE_NAME_PREFIX"])
  name         = each.key
  value        = local.release_settings[each.key]
  env_slug     = var.infisical_env
  workspace_id = var.infisical_project_id
  folder_path  = "/${infisical_secret_folder.release.name}"
}

resource "aws_ecr_repository" "web" {
  name = "prod-my-app-web"
}

resource "aws_ecs_task_definition" "web" {
  family                   = "prod-my-app-web"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn
  container_definitions = jsonencode([
    {
      name         = "web"
      image        = "${aws_ecr_repository.web.repository_url}:${var.image_tag}"
      essential    = true
      portMappings = [{ containerPort = 4000 }]
      environment = [
        { name = "APP_ENV", value = "prod" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret }
      ]
      logConfiguration = {
        logDriver = "awslogs"
        options = {
          awslogs-group         = aws_cloudwatch_log_group.tasks.name
          awslogs-region        = var.region
          awslogs-stream-prefix = "web"
        }
      }
    }
  ])
}

resource "aws_ecs_service" "web" {
  name            = "prod-my-app-web"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.web.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
  depends_on = [infisical_secret.release]
}

resource "aws_ecr_repository" "api" {
  name = "prod-my-app-api"
}

resource "aws_ecs_task_definition" "api" {
  family                   = "prod-my-app-api"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn
  container_definitions = jsonencode([
    {
      name         = "api"
      image        = "${aws_ecr_repository.api.repository_url}:${var.image_tag}"
      essential    = true
      portMappings = [{ containerPort = 4001 }]
      environment = [
        { name = "APP_ENV", value = "prod" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret }
      ]
      logConfiguration = {
        logDriver = "awslogs"
        options = {
          awslogs-group         = aws_cloudwatch_log_group.tasks.name
          awslogs-region        = var.region
          awslogs-stream-prefix = "api"
        }
      }
    }
  ])
}

resource "aws_ecs_service" "api" {
  name            = "prod-my-app-api"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.api.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
  depends_on = [infisical_secret.release]
}

resource "aws_ecr_repository" "ui" {
  name = "prod-my-app-ui"
}

resource "aws_ecs_task_definition" "ui" {
  family                   = "prod-my-app-ui"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn
  container_definitions = jsonencode([
    {
      name         = "ui"
      image        = "${aws_ecr_repository.ui.repository_url}:${var.image_tag}"
      essential    = true
      portMappings = [{ containerPort = 4000 }]
      environment = [
        { name = "PORT", value = "4000" }
      ]
      logConfiguration = {
        logDriver = "awslogs"
        options = {
          awslogs-group         = aws_cloudwatch_log_group.tasks.name
          awslogs-region        = var.region
          awslogs-stream-prefix = "ui"
        }
      }
    }
  ])
}

resource "aws_ecs_service" "ui" {
  name            = "prod-my-app-ui"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.ui.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
  depends_on = [infisical_secret.release]
}

resource "aws_ecr_repository" "orders_queue" {
  name = "prod-my-app-orders-queue"
}

resource "aws_ecs_task_definition" "orders_queue" {
  family                   = "prod-my-app-orders-queue"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  task_role_arn            = aws_iam_role.task.arn
  container_definitions = jsonencode([
    {
      name      = "orders_queue"
      image     = "${aws_ecr_repository.orders_queue.repository_url}:${var.image_tag}"
      essential = true
      environment = [
        { name = "APP_ENV", value = "prod" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret }
      ]
      logConfiguration = {
        logDriver = "awslogs"
        options = {
          awslogs-group         = aws_cloudwatch_log_group.tasks.name
          awslogs-region        = var.region
          awslogs-stream-prefix = "orders_queue"
        }
      }
    }
  ])
}

resource "aws_ecs_service" "orders_queue" {
  name            = "prod-my-app-orders-queue"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.orders_queue.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
  depends_on = [infisical_secret.release]
}

# Seconds a function call may run
variable "function_timeout" {
  type    = number
  default = 60
}

# An RDS Proxy in front of each database, for the functions' connections
variable "db_proxy" {
  type    = bool
  default = false
}

resource "aws_iam_role" "task" {
  name = "prod-my-app-web-api-ui-auth-db-orders-4789b5-task"
  assume_role_policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "ecs-tasks.amazonaws.com" } }]
  })
}

resource "aws_cloudwatch_log_group" "tasks" {
  name              = "/ecs/prod-my-app-web-api-ui-auth-db-orders-4789b5"
  retention_in_days = 14
}

resource "aws_sqs_queue" "orders_dlq" {
  name                      = "prod-orders-dlq"
  message_retention_seconds = 1209600
}

# Named as imm_queue finds it. Visible longer than a function call may run
resource "aws_sqs_queue" "orders" {
  name                       = "prod-orders"
  visibility_timeout_seconds = var.function_timeout * 6
  redrive_policy = jsonencode({
    deadLetterTargetArn = aws_sqs_queue.orders_dlq.arn
    maxReceiveCount     = 5
  })
}

resource "aws_iam_role_policy" "publish_orders" {
  # imm_queue calls CreateQueue and SetQueueAttributes on its first publish
  name = "publish-orders"
  role = aws_iam_role.task.id
  policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = ["sqs:SendMessage", "sqs:GetQueueUrl", "sqs:GetQueueAttributes", "sqs:CreateQueue", "sqs:SetQueueAttributes"], Resource = aws_sqs_queue.orders.arn }]
  })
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

resource "aws_iam_role_policy_attachment" "order_worker_vpc" {
  role       = aws_iam_role.order_worker.name
  policy_arn = "arn:aws:iam::aws:policy/service-role/AWSLambdaVPCAccessExecutionRole"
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
  vpc_config {
    subnet_ids         = local.subnet_ids
    security_group_ids = [aws_security_group.app.id]
  }
  depends_on = [aws_cloudwatch_log_group.order_worker, aws_iam_role_policy_attachment.order_worker_sqs, infisical_secret.release]
}

# Failed messages of a batch go back to the queue alone, then to the dead-letter queue
resource "aws_lambda_event_source_mapping" "order_worker" {
  event_source_arn        = aws_sqs_queue.orders.arn
  function_name           = aws_lambda_function.order_worker.arn
  batch_size              = var.batch_size
  function_response_types = ["ReportBatchItemFailures"]
}

resource "aws_secretsmanager_secret" "my_app_auth_db_proxy" {
  count = var.db_proxy ? 1 : 0
  name  = "prod-my-app-auth-db-proxy"
}

resource "aws_secretsmanager_secret_version" "my_app_auth_db_proxy" {
  count         = var.db_proxy ? 1 : 0
  secret_id     = aws_secretsmanager_secret.my_app_auth_db_proxy[0].id
  secret_string = jsonencode({ username = "postgres", password = local.db_passwords["my_app_auth_db"] })
}

resource "aws_iam_role" "my_app_auth_db_proxy" {
  count = var.db_proxy ? 1 : 0
  name  = "prod-my-app-auth-db-proxy"
  assume_role_policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = "sts:AssumeRole", Principal = { Service = "rds.amazonaws.com" } }]
  })
}

resource "aws_iam_role_policy" "my_app_auth_db_proxy" {
  count = var.db_proxy ? 1 : 0
  role  = aws_iam_role.my_app_auth_db_proxy[0].id
  policy = jsonencode({
    Version   = "2012-10-17"
    Statement = [{ Effect = "Allow", Action = ["secretsmanager:GetSecretValue"], Resource = aws_secretsmanager_secret.my_app_auth_db_proxy[0].arn }]
  })
}

resource "aws_db_proxy" "my_app_auth_db" {
  count                  = var.db_proxy ? 1 : 0
  name                   = "prod-my-app-auth-db-proxy"
  engine_family          = "POSTGRESQL"
  role_arn               = aws_iam_role.my_app_auth_db_proxy[0].arn
  vpc_subnet_ids         = local.subnet_ids
  vpc_security_group_ids = [aws_security_group.app.id]
  require_tls            = true
  auth {
    auth_scheme = "SECRETS"
    iam_auth    = "DISABLED"
    secret_arn  = aws_secretsmanager_secret.my_app_auth_db_proxy[0].arn
  }
}

resource "aws_db_proxy_default_target_group" "my_app_auth_db" {
  count         = var.db_proxy ? 1 : 0
  db_proxy_name = aws_db_proxy.my_app_auth_db[0].name
}

resource "aws_db_proxy_target" "my_app_auth_db" {
  count                  = var.db_proxy ? 1 : 0
  db_proxy_name          = aws_db_proxy.my_app_auth_db[0].name
  target_group_name      = aws_db_proxy_default_target_group.my_app_auth_db[0].name
  db_instance_identifier = aws_db_instance.my_app_auth_db.identifier
}
