#Requires -Version 7.2

$ErrorActionPreference = 'Stop'

$password = Read-Host -Prompt 'PostgreSQL password (kesha_app)' -MaskInput
if ([string]::IsNullOrWhiteSpace($password)) {
    throw 'Password must not be empty.'
}

$previousDbString = $env:DATABASE_URL
$repoRoot = Split-Path -Parent $PSScriptRoot

Push-Location -LiteralPath $repoRoot
try {
    $encoded = [Uri]::EscapeDataString($password)
    $env:DATABASE_URL = "postgres://kesha_app:$($encoded)@127.0.0.1:5432/kesha_ai?sslmode=disable&connect_timeout=5"

    go run ./cmd/dbcheck
    if ($LASTEXITCODE -ne 0) {
        throw "PostgreSQL connection check failed (exit code $LASTEXITCODE)."
    }
}
finally {
    $env:DATABASE_URL = $previousDbString
    Remove-Variable -Name password, encoded -ErrorAction SilentlyContinue
    Pop-Location
}
