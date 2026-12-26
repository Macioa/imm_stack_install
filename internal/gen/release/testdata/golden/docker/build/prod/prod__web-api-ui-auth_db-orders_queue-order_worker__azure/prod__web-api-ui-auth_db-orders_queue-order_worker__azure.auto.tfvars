# prod__web-api-ui-auth_db-orders_queue-order_worker__azure: plain values, written once by immutable -release, then yours.
# image_tag = "<git sha>"  # set by the image pipeline
# location = "eastus"
# subscription_id = "..."
# ingress_cidrs = ["203.0.113.0/24"]  # who may call; required unless the release is -public

# Secrets never go here. Database passwords, most specific first:
#   TF_VAR_db_password (infisical run --env=prod -- terraform apply),
#   <PREFIX>_DATABASE_PASSWORD in the Infisical project below, or a generated one.
# TF_VAR_infisical_client_id and TF_VAR_infisical_client_secret are the machine identity the
# containers read their settings with, all of them from this project (required).
# infisical_project_id = "..."
# infisical_env        = "prod"
# infisical_host       = "https://app.infisical.com"
