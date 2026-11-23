param(
    [switch]$SkipVulnerabilityScan
)

$ErrorActionPreference = "Stop"

Write-Host "== tracked secret pattern scan =="
$patterns = @(
    'oc_sk_[A-Za-z0-9]',
    'sk-[A-Za-z0-9]{20,}',
    'BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY',
    'postgres://[^[:space:]]+:[^[:space:]]+@'
)
$found = @()
foreach ($pattern in $patterns) {
    $matches = git grep -l -E $pattern -- . 2>$null
    if ($matches) { $found += $matches }
}
if ($found.Count -gt 0) {
    Write-Host "Patterns were found; verify they are local/test placeholders:"
    $found | Sort-Object -Unique
}

Write-Host "== go vet =="
go vet ./...
if ($LASTEXITCODE -ne 0) { throw "go vet failed" }

if (-not $SkipVulnerabilityScan) {
    Write-Host "== go vulnerability scan =="
    go run golang.org/x/vuln/cmd/govulncheck@latest ./...
    if ($LASTEXITCODE -ne 0) { throw "govulncheck failed" }
}

Write-Host "security scan completed"
