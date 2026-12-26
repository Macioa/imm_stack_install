#!/usr/bin/env sh
# Installs and starts floci-gcp, the GCP emulator. Usage: gcp.sh [start|stop|status]
HEALTH_PATH=/health exec sh "$(dirname "$0")/emulator.sh" "${1:-start}" imm_cloud_gcp floci/floci-gcp:0.16.0 4588 FLOCI_GCP_HOSTNAME=host.docker.internal FLOCI_GCP_SERVICES_CLOUDRUN_EXECUTION_URL_HOST_SUFFIX=localhost FLOCI_GCP_SERVICES_CLOUDRUN_EXECUTION_STARTUP_TIMEOUT=90s FLOCI_GCP_SERVICES_CLOUDSQL_POSTGRES17_IMAGE=imm_cloud_sql:17
