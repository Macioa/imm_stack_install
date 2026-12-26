# prod__web-api-ui-auth_db-orders_queue-order_worker__aws: plain values, written once by immutable -release, then yours.
# image_tag = "<git sha>"  # set by the image pipeline
region = "us-east-1"
# vpc_id     = "vpc-..."       # empty: the account's default VPC
# subnet_ids = ["subnet-..."]  # empty: that VPC's subnets
# ingress_cidrs = ["0.0.0.0/0"]
# certificate_arn = "arn:aws:acm:..."  # required by a -public release
# public_subnet_ids = ["subnet-..."]   # -public: empty, subnet_ids

# Secrets never go here. Database passwords, most specific first:
#   TF_VAR_db_password (infisical run --env=prod -- terraform apply),
#   <PREFIX>_DATABASE_PASSWORD in the Infisical project below, or a generated one.
# TF_VAR_infisical_client_id and TF_VAR_infisical_client_secret are the machine identity the
# containers read their settings with, all of them from this project (required).
# infisical_project_id = "..."
# infisical_env        = "prod"
# infisical_host       = "https://app.infisical.com"

# Function workers (process_on): messages per call and concurrent calls at most
# batch_size = 1
# order_worker_max_concurrency = 7
