# prod__web-api-ui-auth_db-orders_queue-order_worker__gcp: plain values, written once by immutable -release, then yours.
# image_tag = "<git sha>"  # set by the image pipeline
region = "us-central1"
# project    = "my-project"  # empty: the project of the gcloud credentials
# network    = "default"
# subnetwork = "default"
# public_access = true       # anyone may call; false: only callers with a Google login

# Secrets never go here. Database passwords, most specific first:
#   TF_VAR_db_password (infisical run --env=prod -- terraform apply),
#   <PREFIX>_DATABASE_PASSWORD in the Infisical project below, or a generated one.
# TF_VAR_infisical_client_id and TF_VAR_infisical_client_secret are the machine identity the
# containers read their settings with, all of them from this project (required).
# infisical_project_id = "..."
# infisical_env        = "prod"
# infisical_host       = "https://app.infisical.com"
