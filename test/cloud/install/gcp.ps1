# Installs and starts floci-gcp, the GCP emulator. Usage: gcp.ps1 [start|stop|status]
param([string]$Action = "start")
& "$PSScriptRoot\emulator.ps1" -Action $Action -Name imm_cloud_gcp -Image floci/floci-gcp:0.16.0 -Port 4588 -HealthPath /health `
  -Environment "FLOCI_GCP_HOSTNAME=host.docker.internal", "FLOCI_GCP_SERVICES_CLOUDRUN_EXECUTION_URL_HOST_SUFFIX=localhost", `
    "FLOCI_GCP_SERVICES_CLOUDRUN_EXECUTION_STARTUP_TIMEOUT=90s", "FLOCI_GCP_SERVICES_CLOUDSQL_POSTGRES17_IMAGE=imm_cloud_sql:17"
