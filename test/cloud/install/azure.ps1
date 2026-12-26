# Installs and starts floci-az, the Azure emulator, with the TLS Terraform needs. Usage: azure.ps1 [start|stop|status]
param([string]$Action = "start")
& "$PSScriptRoot\emulator.ps1" -Action $Action -Name imm_cloud_azure -Image floci/floci-az:0.20.0 -Port 4577 -HealthPath /_floci/tls-cert `
  -Environment "FLOCI_AZ_HOSTNAME=host.docker.internal", "FLOCI_AZ_TLS_ENABLED=true", "FLOCI_AZ_SERVICES_POSTGRES_IMAGE=imm_cloud_postgres:17", "FLOCI_AZ_SERVICES_CONTAINER_APPS_MOCKED=false", "FLOCI_AZ_SERVICES_SERVICE_BUS_MOCKED=false"
