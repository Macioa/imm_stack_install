# Shared by aws.ps1, azure.ps1 and gcp.ps1: starts, stops or checks one emulator container.
# An existing container is started again, never replaced, and nothing here deletes one.
param(
  [ValidateSet("start", "stop", "status")][string]$Action = "start",
  [Parameter(Mandatory)][string]$Name,
  [Parameter(Mandatory)][string]$Image,
  [Parameter(Mandatory)][int]$Port,
  [Parameter(Mandatory)][string]$HealthPath,
  [string[]]$Environment = @()
)

function Test-Emulator {
  try { (Invoke-WebRequest -UseBasicParsing -TimeoutSec 3 "http://localhost:$Port$HealthPath").StatusCode -eq 200 }
  catch { $false }
}

function Wait-Emulator {
  foreach ($try in 1..60) {
    if (Test-Emulator) { return }
    Start-Sleep -Seconds 1
  }
  docker logs --tail 30 $Name
  throw "$Name did not answer on port $Port"
}

function New-Emulator {
  if (-not (docker images -q $Image)) { docker pull $Image }
  $variables = $Environment | ForEach-Object { "-e"; $_ }
  docker run -d --name $Name -u root --add-host host.docker.internal:host-gateway `
    -p "127.0.0.1:${Port}:$Port" -v /var/run/docker.sock:/var/run/docker.sock @variables $Image | Out-Null
  if ($LASTEXITCODE) { throw "$Name did not start" }
}

function Start-Emulator {
  docker info --format "{{.ServerVersion}}" | Out-Null
  if ($LASTEXITCODE) { throw "Docker is not running" }
  if (docker ps -aq --filter "name=^$Name$") { docker start $Name | Out-Null } else { New-Emulator }
  Wait-Emulator
  Write-Output "$Name is ready on http://localhost:$Port"
}

switch ($Action) {
  "start" { Start-Emulator }
  "stop" { docker stop $Name }
  "status" { if (Test-Emulator) { "$Name is ready" } else { throw "$Name does not answer" } }
}
