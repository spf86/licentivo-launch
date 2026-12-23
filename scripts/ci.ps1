[CmdletBinding()]
param(
    [ValidateSet('all', 'tidy', 'vet', 'test', 'node', 'openapi', 'docs')]
    [string]$Target = 'all'
)
$ErrorActionPreference = 'Stop'
Set-Location (Join-Path $PSScriptRoot '..')

function Invoke-Step([string]$Name, [scriptblock]$Body) {
    Write-Host "== $Name"
    & $Body
    if ($LASTEXITCODE -ne 0) {
        throw "$Name failed with exit code $LASTEXITCODE"
    }
}

$steps = [ordered]@{
    tidy    = { go mod tidy -diff }
    vet     = { go vet ./... }
    test    = { go test -count=1 ./... }
    node    = {
        $files = Get-ChildItem -LiteralPath scripts -Filter '*.test.mjs' | ForEach-Object { $_.FullName }
        node --test @files
    }
    openapi = { node scripts/check-openapi.mjs }
    docs    = { node scripts/http-testing-docs.mjs --check }
}

foreach ($key in $steps.Keys) {
    if ($Target -in @('all', $key)) {
        Invoke-Step $key $steps[$key]
    }
}
