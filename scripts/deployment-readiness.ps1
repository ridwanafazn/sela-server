param(
    [switch]$SkipBuild,
    [switch]$RunBackupCheck,
    [string]$EnvFile = ".env.staging.local",
    [string]$Image = "sela-server:staging-local"
)

$ErrorActionPreference = "Stop"

Write-Host "== compose parity =="
docker compose -f compose.staging.yml config --quiet
if ($LASTEXITCODE -ne 0) { throw "compose config failed" }

Write-Host "== formatting, vet, unit tests =="
$unformatted = gofmt -l .
if ($unformatted) {
    throw "gofmt required for: $unformatted"
}
go vet ./...
if ($LASTEXITCODE -ne 0) { throw "go vet failed" }
go test ./...
if ($LASTEXITCODE -ne 0) { throw "unit tests failed" }

if (-not $SkipBuild) {
    Write-Host "== container build =="
    docker build -t $Image .
    if ($LASTEXITCODE -ne 0) { throw "docker build failed" }
}

if ($RunBackupCheck) {
    Write-Host "== backup/restore drill =="
    & (Join-Path $PSScriptRoot "backup-verify.ps1") -EnvFile $EnvFile -OutputDir "backups/deployment-readiness"
    if ($LASTEXITCODE -ne 0) { throw "backup/restore drill failed" }
}

Write-Host "deployment readiness checks passed"
