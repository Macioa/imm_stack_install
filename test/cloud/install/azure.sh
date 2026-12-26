#!/usr/bin/env sh
# Installs and starts floci-az, the Azure emulator, with the TLS Terraform needs. Usage: azure.sh [start|stop|status]
HEALTH_PATH=/_floci/tls-cert exec sh "$(dirname "$0")/emulator.sh" "${1:-start}" imm_cloud_azure floci/floci-az:0.20.0 4577 FLOCI_AZ_HOSTNAME=host.docker.internal FLOCI_AZ_TLS_ENABLED=true FLOCI_AZ_SERVICES_POSTGRES_IMAGE=imm_cloud_postgres:17 FLOCI_AZ_SERVICES_CONTAINER_APPS_MOCKED=false FLOCI_AZ_SERVICES_SERVICE_BUS_MOCKED=false
