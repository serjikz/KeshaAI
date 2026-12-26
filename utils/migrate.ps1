#Requires -Version 7.2
[CmdletBinding()]
param(
    [ValidateSet('status', 'up')]
    [string]$Action = 'status'
)

$ErrorActionPreference = 'Stop'

$goose = Get-Command goose -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $goose) {
    throw 'Goose is not installed or is not on PATH. See docs/manual/migrations.md.'
}

$migrationsDir = Join-Path (Split-Path -Parent $PSScriptRoot) 'migrations'
if (-not (Test-Path -LiteralPath $migrationsDir -PathType Container)) {
    throw "Migration directory not found: $migrationsDir"
}
if (-not (Get-ChildItem -LiteralPath $migrationsDir -Filter '*.sql' -File)) {
    throw "No SQL migrations found in: $migrationsDir"
}

Write-Host 'Target: postgres@127.0.0.1:5432/kesha_ai'
$password = Read-Host -Prompt 'PostgreSQL password (postgres)' -MaskInput
if ([string]::IsNullOrWhiteSpace($password)) {
    throw 'Password must not be empty.'
}

$previousDriver = $env:GOOSE_DRIVER
$previousDbString = $env:GOOSE_DBSTRING

try {
    $encoded = [Uri]::EscapeDataString($password)
    $env:GOOSE_DRIVER = 'postgres'
    $env:GOOSE_DBSTRING = "postgres://postgres:$($encoded)@127.0.0.1:5432/kesha_ai?sslmode=disable"

    & $goose.Source -env=none -dir $migrationsDir -table goose_db_version $Action
    if ($LASTEXITCODE -ne 0) {
        throw "Goose $Action failed (exit code $LASTEXITCODE)."
    }

    if ($Action -eq 'up') {
        & $goose.Source -env=none -dir $migrationsDir -table goose_db_version status
        if ($LASTEXITCODE -ne 0) {
            throw "Goose up succeeded, but status check failed (exit code $LASTEXITCODE)."
        }
    }
}
finally {
    # Restore the caller's environment, even if Goose fails.
    $env:GOOSE_DRIVER = $previousDriver
    $env:GOOSE_DBSTRING = $previousDbString
    Remove-Variable -Name password, encoded -ErrorAction SilentlyContinue
}
