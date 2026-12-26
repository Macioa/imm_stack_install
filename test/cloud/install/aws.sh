#!/usr/bin/env sh
# Installs and starts floci, the AWS emulator. Usage: aws.sh [start|stop|status]
HEALTH_PATH=/_localstack/health exec sh "$(dirname "$0")/emulator.sh" "${1:-start}" imm_cloud_aws floci/floci:2.7.0 4566 FLOCI_HOSTNAME=host.docker.internal FLOCI_SERVICES_RDS_DEFAULT_POSTGRES_IMAGE=imm_cloud_postgres:17
