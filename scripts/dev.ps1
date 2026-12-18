<#
.SYNOPSIS
  Development tasks. Run from anywhere: .\scripts\dev.ps1 <task>

  setup    first time: .env with random passwords, a development master key, web packages
  up       start the database and the file storage in Docker
  migrate  apply the database scripts
  seed     fill the empty database with mock data (two schools)
  reset    remove the database and files, then up, migrate and seed again
  server   run the Go server on this machine (http://localhost:8080)
  web      run the web app on this machine (http://localhost:5173)
  dev      up + migrate, then the server in a new window and the web app here
  spec     regenerate api/openapi.json and the app's API types
  test     server and app tests (needs the database up)
  check    format, vet, build both, and check the spec is current
  stack    build the images and run them like the school server, over http on :8080
  e2e      Playwright tests against the running stack (start it with: stack, then seed)
  drill    dump the database, restore it to a scratch database and compare row counts
  down     stop the containers (data is kept)
  psql     open psql on the development database
#>
param([Parameter(Position = 0)][string]$Task = "help", [Parameter(ValueFromRemainingArguments)][string[]]$Rest)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
$env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User')

function Read-DotEnv {
  $file = Join-Path $Root ".env"
  if (-not (Test-Path $file)) { throw ".env is missing: run .\scripts\dev.ps1 setup" }
  foreach ($line in Get-Content $file) {
    if ($line -match '^\s*([A-Z0-9_]+)\s*=\s*(.*)\s*$') { Set-Item "env:$($Matches[1])" $Matches[2] }
  }
  $env:AID_DATABASE_URL = "postgres://aid_server:$($env:AID_SERVER_DB_PASSWORD)@localhost:$(Get-Port AID_DB_PORT 5432)/aid?sslmode=disable"
  $env:AID_OWNER_DATABASE_URL = "postgres://aid_owner:$($env:AID_OWNER_DB_PASSWORD)@localhost:$(Get-Port AID_DB_PORT 5432)/aid?sslmode=disable"
  $env:AID_S3_ENDPOINT = "http://localhost:$(Get-Port AID_S3_PORT 8333)"
  $env:AID_MASTER_KEY_FILE = Join-Path $Root "secrets\master.key"
  $tiles = Join-Path $Root "deploy\tiles"
  if (Test-Path (Join-Path $tiles "area.pmtiles")) { $env:AID_TILES_DIR = $tiles }
}

function Get-Port($name, $default) { $v = [Environment]::GetEnvironmentVariable($name); if ($v) { $v } else { $default } }

function New-Secret([int]$bytes = 24) {
  $b = New-Object byte[] $bytes
  [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b)
  $s = [Convert]::ToBase64String($b) -replace '[+/=]', ''
  $s.Substring(0, [Math]::Min(32, $s.Length))
}

function Invoke-Native([string]$exe, [string[]]$arguments, [string]$dir = $Root) {
  Push-Location $dir
  try {
    & $exe @arguments
    if ($LASTEXITCODE -ne 0) { throw "$exe $($arguments -join ' ') failed ($LASTEXITCODE)" }
  } finally { Pop-Location }
}

function Invoke-Server([string[]]$arguments) { Invoke-Native "go" (@("run", "./cmd/server") + $arguments) (Join-Path $Root "server") }

function Wait-Database {
  for ($i = 0; $i -lt 60; $i++) {
    $state = docker inspect --format '{{.State.Health.Status}}' (docker compose -f (Join-Path $Root "compose.yaml") ps -q db) 2>$null
    if ($state -eq "healthy") { return }
    Start-Sleep -Seconds 1
  }
  throw "the database did not become ready"
}

switch ($Task) {
  "setup" {
    $envFile = Join-Path $Root ".env"
    if (-not (Test-Path $envFile)) {
      $text = Get-Content (Join-Path $Root ".env.example") -Raw
      foreach ($k in "AID_OWNER_DB_PASSWORD", "AID_SERVER_DB_PASSWORD", "AID_S3_ACCESS_KEY", "AID_S3_SECRET_KEY") {
        $text = $text -replace "(?m)^$k=.*$", "$k=$(New-Secret)"
      }
      [IO.File]::WriteAllText($envFile, $text, (New-Object Text.UTF8Encoding($false)))
      Write-Host ".env written with random passwords"
    }
    $keyFile = Join-Path $Root "secrets\master.key"
    if (-not (Test-Path $keyFile)) {
      New-Item -ItemType Directory -Force (Split-Path $keyFile) | Out-Null
      Push-Location (Join-Path $Root "server"); $key = go run ./cmd/server key new; Pop-Location
      [IO.File]::WriteAllText($keyFile, $key.Trim(), (New-Object Text.UTF8Encoding($false)))
      Write-Host "development master key written to secrets\master.key (never commit it)"
    }
    Invoke-Native "npm" @("install", "--no-audit", "--no-fund") (Join-Path $Root "web")
  }
  "up" { Read-DotEnv; Invoke-Native "docker" @("compose", "up", "-d", "db", "files"); Wait-Database }
  "migrate" { Read-DotEnv; Invoke-Server @("migrate") }
  "seed" { Read-DotEnv; Invoke-Server (@("seed") + $Rest) }
  "reset" {
    Read-DotEnv
    Invoke-Native "docker" @("compose", "down", "-v")
    Invoke-Native "docker" @("compose", "up", "-d", "db", "files"); Wait-Database
    Invoke-Server @("migrate"); Invoke-Server @("seed")
  }
  "server" { Read-DotEnv; Invoke-Server @("serve") }
  "web" { Invoke-Native "npm" @("run", "dev") (Join-Path $Root "web") }
  "dev" {
    Read-DotEnv
    Invoke-Native "docker" @("compose", "up", "-d", "db", "files"); Wait-Database
    Invoke-Server @("migrate")
    Start-Process powershell -ArgumentList "-NoExit", "-File", (Join-Path $PSScriptRoot "dev.ps1"), "server"
    Invoke-Native "npm" @("run", "dev") (Join-Path $Root "web")
  }
  "spec" {
    Read-DotEnv
    Invoke-Server @("spec")
    Invoke-Native "npm" @("run", "gen") (Join-Path $Root "web")
  }
  "test" {
    Read-DotEnv
    $env:AID_TEST_OWNER_URL = $env:AID_OWNER_DATABASE_URL
    Invoke-Native "go" @("test", "./...") (Join-Path $Root "server")
    Invoke-Native "npm" @("test") (Join-Path $Root "web")
  }
  "check" {
    Read-DotEnv
    $unformatted = & gofmt -l (Join-Path $Root "server")
    if ($unformatted) { throw "not formatted with gofmt:`n$unformatted" }
    Invoke-Native "go" @("vet", "./...") (Join-Path $Root "server")
    Invoke-Server @("spec", "--check")
    Invoke-Native "npm" @("run", "build") (Join-Path $Root "web")
  }
  "stack" {
    Read-DotEnv
    Invoke-Native "docker" @("compose", "--profile", "stack", "up", "-d", "--build")
    Write-Host "running on http://localhost:$(Get-Port AID_HTTP_PORT 8080). Mock data: docker compose run --rm server seed"
  }
  "e2e" {
    Read-DotEnv
    $env:E2E_BASE_URL = if ($env:E2E_BASE_URL) { $env:E2E_BASE_URL } else { "http://localhost:$(Get-Port AID_HTTP_PORT 8080)" }
    Invoke-Native "npx" @("playwright", "install", "chromium") (Join-Path $Root "web")
    Invoke-Native "npx" (@("playwright", "test") + $Rest) (Join-Path $Root "web")
  }
  "drill" {
    Read-DotEnv
    $pw = $env:AID_OWNER_DB_PASSWORD
    $compose = @("compose", "-f", (Join-Path $Root "compose.yaml"), "exec", "-T", "-e", "PGPASSWORD=$pw", "db")
    docker @compose sh -c "pg_dump -U aid_owner --format=custom --file=/tmp/aid.dump aid && dropdb -U aid_owner --if-exists aid_restore && createdb -U aid_owner aid_restore && pg_restore -U aid_owner --no-owner --role=aid_owner -d aid_restore /tmp/aid.dump"
    $counts = "select 'application', count(*) from application union all select 'document', count(*) from document union all select 'event', count(*) from application_event union all select 'nik_enc', count(nik_enc) from application union all select 'keys', count(*) from encryption_key"
    $live = docker @compose psql -U aid_owner -d aid -t -A -c $counts
    $copy = docker @compose psql -U aid_owner -d aid_restore -t -A -c $counts
    docker @compose sh -c "dropdb -U aid_owner aid_restore; rm -f /tmp/aid.dump"
    if (($live -join "`n") -ne ($copy -join "`n")) { throw "restore differs`nlive:`n$live`ncopy:`n$copy" }
    Write-Host "restore matches:`n$($live -join "`n")"
  }
  "down" { Invoke-Native "docker" @("compose", "--profile", "stack", "--profile", "school", "down") }
  "psql" { Read-DotEnv; docker compose -f (Join-Path $Root "compose.yaml") exec db psql -U aid_owner -d aid }
  default { Get-Help $PSCommandPath -Detailed | Out-String | Write-Host }
}
