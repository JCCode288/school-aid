<# Runs the Go server on this machine against the Docker database; see dev.ps1 for the other tasks. #>
$ErrorActionPreference = "Continue"
$Root = Split-Path -Parent $PSScriptRoot
foreach ($l in Get-Content (Join-Path $Root ".env")) { if ($l -match '^([A-Z0-9_]+)=(.*)$') { Set-Item "env:$($Matches[1])" $Matches[2] } }
$port = if ($env:AID_DB_PORT) { $env:AID_DB_PORT } else { "5432" }
$env:AID_DATABASE_URL = "postgres://aid_server:$($env:AID_SERVER_DB_PASSWORD)@localhost:$port/aid?sslmode=disable"
$env:AID_OWNER_DATABASE_URL = "postgres://aid_owner:$($env:AID_OWNER_DB_PASSWORD)@localhost:$port/aid?sslmode=disable"
$env:AID_S3_ENDPOINT = "http://localhost:8333"
$env:AID_MASTER_KEY_FILE = Join-Path $Root "secrets\master.key"
$tiles = Join-Path $Root "deploy\tiles"; if (Test-Path (Join-Path $tiles "area.pmtiles")) { $env:AID_TILES_DIR = $tiles }
$web = Join-Path $Root "web\dist"; if ((Test-Path $web) -and -not $env:AID_NO_WEB) { $env:AID_WEB_DIR = $web }
$env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')
Set-Location (Join-Path $Root "server")
go run ./cmd/server @args