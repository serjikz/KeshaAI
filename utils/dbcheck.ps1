#Requires -Version 7.2

$ErrorActionPreference = 'Stop'

$repoRoot = Split-Path -Parent $PSScriptRoot

Push-Location -LiteralPath $repoRoot
try {
    go run ./cmd/dbcheck
    if ($LASTEXITCODE -ne 0) {
        throw "PostgreSQL connection check failed (exit code $LASTEXITCODE)."
    }
}
finally {
    Pop-Location
}
