param(
    [switch]$Watch,
    [string]$Path = ""
)

$repoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($Path)) {
    $Path = Join-Path $repoRoot "test\eval\reports\generation-progress.json"
}

function Read-Progress {
    if (-not (Test-Path $Path)) {
        Write-Host "Menunggu file progres: $Path"
        return $null
    }
    try {
        return Get-Content $Path -Raw | ConvertFrom-Json
    } catch {
        Write-Host "File progres sedang ditulis; mencoba lagi..."
        return $null
    }
}

function Show-Progress {
    param($Progress)
    $width = 30
    $filled = [math]::Round($width * [double]$Progress.percent / 100)
    if ($filled -lt 0) { $filled = 0 }
    if ($filled -gt $width) { $filled = $width }
    $bar = ("#" * $filled) + ("-" * ($width - $filled))
    $case = if ($Progress.total -gt 0) { "$($Progress.case)/$($Progress.total)" } else { "0/0" }
    Write-Host ("{0} [{1}] {2,3}%  {3}  elapsed={4}s  eta={5}s  status={6}" -f `
        $Progress.phase, $bar, [math]::Round([double]$Progress.percent), $case, `
        $Progress.elapsed_seconds, $Progress.eta_seconds, $Progress.status)
}

if (-not $Watch) {
    $progress = Read-Progress
    if ($null -ne $progress) { Show-Progress $progress }
    exit 0
}

while ($true) {
    Clear-Host
    $progress = Read-Progress
    if ($null -ne $progress) {
        Show-Progress $progress
        if ($progress.status -eq "done") { break }
    }
    Start-Sleep -Seconds 2
}
