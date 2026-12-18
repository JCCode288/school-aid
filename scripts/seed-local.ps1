<#
  Resets the development database and runs migrate and seed, printing only the last lines.
  Direct calls, because docker prints progress on stderr and dev.ps1 treats that as an error.
#>
$ErrorActionPreference = "Continue"
$Root = Split-Path -Parent $PSScriptRoot
foreach ($l in Get-Content (Join-Path $Root ".env")) { if ($l -match '^([A-Z0-9_]+)=(.*)$') { Set-Item "env:$($Matches[1])" $Matches[2] } }
$port = if ($env:AID_DB_PORT) { $env:AID_DB_PORT } else { "5432" }
$env:AID_DATABASE_URL = "postgres://aid_server:$($env:AID_SERVER_DB_PASSWORD)@localhost:$port/aid?sslmode=disable"
$env:AID_OWNER_DATABASE_URL = "postgres://aid_owner:$($env:AID_OWNER_DB_PASSWORD)@localhost:$port/aid?sslmode=disable"
$env:AID_S3_ENDPOINT = "http://localhost:8333"
$env:AID_MASTER_KEY_FILE = Join-Path $Root "secrets\master.key"
$env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')
Set-Location $Root
docker compose down -v 2>&1 | Out-Null
docker compose up -d db files 2>&1 | Out-Null
Start-Sleep 12
Set-Location (Join-Path $Root "server")
go run ./cmd/server migrate 2>&1 | Out-String | Write-Host
go run ./cmd/server seed 2>&1 | Out-String | Write-Host
