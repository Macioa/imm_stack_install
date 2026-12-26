# Installs and starts floci, the AWS emulator. Usage: aws.ps1 [start|stop|status]
param([string]$Action = "start")
& "$PSScriptRoot\emulator.ps1" -Action $Action -Name imm_cloud_aws -Image floci/floci:2.7.0 -Port 4566 -HealthPath /_localstack/health `
  -Environment "FLOCI_HOSTNAME=host.docker.internal", "FLOCI_SERVICES_RDS_DEFAULT_POSTGRES_IMAGE=imm_cloud_postgres:17"
