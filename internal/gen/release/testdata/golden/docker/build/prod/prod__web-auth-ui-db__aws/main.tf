# prod__web-auth-ui-db on AWS: written once by immutable -release; only -force overwrites it.
# Images: build each target of prod__web-auth-ui-db.dockerfile and push it as <component>:${var.image_tag}.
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

# The ACM certificate of the address the APIs are called at, in this region
variable "certificate_arn" {
  type = string
}

# Empty: subnet_ids. Set it when the containers run in private subnets: a load balancer needs public ones
variable "public_subnet_ids" {
  type    = list(string)
  default = null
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
    my_app_db = coalesce(var.db_password, try(local.secrets["MY_APP_DATABASE_PASSWORD"].value, null), random_password.my_app_db.result)
  }
}

resource "random_password" "my_app_db" {
  length  = 32
  special = false
}

resource "aws_ecs_cluster" "app" {
  name = "prod-my-app-web-auth-ui-db"
}

resource "aws_iam_role" "task_execution" {
  name = "prod-my-app-web-auth-ui-db-task-execution"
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
  name   = "prod-my-app-web-auth-ui-db"
  vpc_id = local.vpc_id
  ingress {
    from_port = 0
    to_port   = 0
    protocol  = "-1"
    self      = true
  }
  ingress {
    from_port       = 4000
    to_port         = 4000
    protocol        = "tcp"
    security_groups = [aws_security_group.public.id]
  }
  ingress {
    from_port       = 4002
    to_port         = 4002
    protocol        = "tcp"
    security_groups = [aws_security_group.public.id]
  }
  egress {
    from_port   = 0
    to_port     = 0
    protocol    = "-1"
    cidr_blocks = ["0.0.0.0/0"]
  }
}

resource "aws_db_subnet_group" "app" {
  name       = "prod-my-app-web-auth-ui-db"
  subnet_ids = local.subnet_ids
}

resource "aws_db_instance" "my_app_db" {
  identifier                = "prod-my-app-db"
  engine                    = "postgres"
  engine_version            = "17"
  instance_class            = "db.t4g.micro"
  allocated_storage         = 20
  db_name                   = "my_app_db"
  username                  = "postgres"
  password                  = local.db_passwords["my_app_db"]
  db_subnet_group_name      = aws_db_subnet_group.app.name
  vpc_security_group_ids    = [aws_security_group.app.id]
  final_snapshot_identifier = "prod-my-app-db-final"
}

# How the containers reach the databases and queues. Terraform's Infisical login needs write access
# here; a secret of the same name in the project's root wins over these
resource "infisical_secret_folder" "release" {
  name             = "prod-my-app-web-auth-ui-db"
  environment_slug = var.infisical_env
  project_id       = var.infisical_project_id
  folder_path      = "/"
}

locals {
  release_settings = {
    MY_APP_DATABASE_HOST     = aws_db_instance.my_app_db.address
    MY_APP_DATABASE_NAME     = "my_app_db"
    MY_APP_DATABASE_USER     = "postgres"
    MY_APP_DATABASE_PASSWORD = local.db_passwords["my_app_db"]
    MY_APP_DATABASE_SSL      = "true"
    MY_APP_DATABASE_SSL_CA   = "/etc/ssl/aws-databases.pem"
  }
}

resource "infisical_secret" "release" {
  for_each     = toset(["MY_APP_DATABASE_HOST", "MY_APP_DATABASE_NAME", "MY_APP_DATABASE_USER", "MY_APP_DATABASE_PASSWORD", "MY_APP_DATABASE_SSL", "MY_APP_DATABASE_SSL_CA"])
  name         = each.key
  value        = local.release_settings[each.key]
  env_slug     = var.infisical_env
  workspace_id = var.infisical_project_id
  folder_path  = "/${infisical_secret_folder.release.name}"
}

# Anyone in ingress_cidrs may call the APIs here, and nothing else
resource "aws_security_group" "public" {
  name   = "prod-my-app-web-auth-ui-db-public"
  vpc_id = local.vpc_id
  ingress {
    from_port   = 80
    to_port     = 80
    protocol    = "tcp"
    cidr_blocks = var.ingress_cidrs
  }
  ingress {
    from_port   = 443
    to_port     = 443
    protocol    = "tcp"
    cidr_blocks = var.ingress_cidrs
  }
  ingress {
    from_port   = 4002
    to_port     = 4002
    protocol    = "tcp"
    cidr_blocks = var.ingress_cidrs
  }
  ingress {
    from_port   = 4000
    to_port     = 4000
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

resource "aws_lb" "public" {
  name               = "prod-my-app-web-auth-ui-db"
  load_balancer_type = "application"
  security_groups    = [aws_security_group.public.id]
  subnets            = var.public_subnet_ids != null ? var.public_subnet_ids : local.subnet_ids
}

resource "aws_lb_listener" "to_https" {
  load_balancer_arn = aws_lb.public.arn
  port              = 80
  protocol          = "HTTP"
  default_action {
    type = "redirect"
    redirect {
      port        = "443"
      protocol    = "HTTPS"
      status_code = "HTTP_301"
    }
  }
}

resource "aws_lb_target_group" "web" {
  name        = "prod-my-app-web-auth-ui-db-web"
  port        = 4000
  protocol    = "HTTP"
  target_type = "ip"
  vpc_id      = local.vpc_id
  health_check {
    path    = "/"
    matcher = "200-499"
  }
}

resource "aws_lb_listener" "web" {
  load_balancer_arn = aws_lb.public.arn
  port              = 443
  protocol          = "HTTPS"
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  certificate_arn   = var.certificate_arn
  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.web.arn
  }
}

resource "aws_lb_target_group" "auth" {
  name        = "prod-my-app-web-auth-ui-db-auth"
  port        = 4002
  protocol    = "HTTP"
  target_type = "ip"
  vpc_id      = local.vpc_id
  health_check {
    path    = "/"
    matcher = "200-499"
  }
}

resource "aws_lb_listener" "auth" {
  load_balancer_arn = aws_lb.public.arn
  port              = 4002
  protocol          = "HTTPS"
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  certificate_arn   = var.certificate_arn
  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.auth.arn
  }
}

resource "aws_lb_target_group" "ui" {
  name        = "prod-my-app-web-auth-ui-db-ui"
  port        = 4000
  protocol    = "HTTP"
  target_type = "ip"
  vpc_id      = local.vpc_id
  health_check {
    path    = "/"
    matcher = "200-499"
  }
}

resource "aws_lb_listener" "ui" {
  load_balancer_arn = aws_lb.public.arn
  port              = 4000
  protocol          = "HTTPS"
  ssl_policy        = "ELBSecurityPolicy-TLS13-1-2-2021-06"
  certificate_arn   = var.certificate_arn
  default_action {
    type             = "forward"
    target_group_arn = aws_lb_target_group.ui.arn
  }
}

# Point the certificate's domain here
output "public_host" {
  value = aws_lb.public.dns_name
}

output "public_ports" {
  value = {
    web  = 443
    auth = 4002
    ui   = 4000
  }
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
  health_check_grace_period_seconds = 60
  load_balancer {
    target_group_arn = aws_lb_target_group.web.arn
    container_name   = "web"
    container_port   = 4000
  }
  depends_on = [infisical_secret.release, aws_lb_listener.web]
}

resource "aws_ecr_repository" "auth" {
  name = "prod-my-app-auth"
}

resource "aws_ecs_task_definition" "auth" {
  family                   = "prod-my-app-auth"
  requires_compatibilities = ["FARGATE"]
  network_mode             = "awsvpc"
  cpu                      = 256
  memory                   = 512
  execution_role_arn       = aws_iam_role.task_execution.arn
  container_definitions = jsonencode([
    {
      name         = "auth"
      image        = "${aws_ecr_repository.auth.repository_url}:${var.image_tag}"
      essential    = true
      portMappings = [{ containerPort = 4002 }]
      environment = [
        { name = "APP_ENV", value = "prod" },
        { name = "INFISICAL_PROJECT_ID", value = var.infisical_project_id },
        { name = "INFISICAL_ENV", value = var.infisical_env },
        { name = "INFISICAL_SITE_URL", value = var.infisical_host },
        { name = "INFISICAL_CLIENT_ID", value = var.infisical_client_id },
        { name = "INFISICAL_CLIENT_SECRET", value = var.infisical_client_secret }
      ]
    }
  ])
}

resource "aws_ecs_service" "auth" {
  name            = "prod-my-app-auth"
  cluster         = aws_ecs_cluster.app.id
  task_definition = aws_ecs_task_definition.auth.arn
  desired_count   = 1
  launch_type     = "FARGATE"
  network_configuration {
    subnets          = local.subnet_ids
    security_groups  = [aws_security_group.app.id]
    assign_public_ip = var.assign_public_ip
  }
  health_check_grace_period_seconds = 60
  load_balancer {
    target_group_arn = aws_lb_target_group.auth.arn
    container_name   = "auth"
    container_port   = 4002
  }
  depends_on = [infisical_secret.release, aws_lb_listener.auth]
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
  health_check_grace_period_seconds = 60
  load_balancer {
    target_group_arn = aws_lb_target_group.ui.arn
    container_name   = "ui"
    container_port   = 4000
  }
  depends_on = [infisical_secret.release, aws_lb_listener.ui]
}
