# One-click build: build frontend -> copy dist to server\web\dist -> compile Go binary with embedded frontend.
# Usage: .\build.ps1
# Cross-compile example: $env:GOOS='linux'; $env:GOARCH='amd64'; .\build.ps1
$ErrorActionPreference = 'Stop'

$RootDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$FrontDir = Join-Path $RootDir 'front'
$ServerDir = Join-Path $RootDir 'server'
$EmbedDir = Join-Path $ServerDir 'web\dist'

Write-Host '==> [1/3] Building frontend'
Push-Location $FrontDir
try {
    if (Test-Path 'package-lock.json') {
        npm ci --no-audit --no-fund
    } else {
        npm install --no-audit --no-fund
    }
    if ($LASTEXITCODE -ne 0) { throw 'npm install failed' }
    npm run build
    if ($LASTEXITCODE -ne 0) { throw 'frontend build failed' }
} finally {
    Pop-Location
}

Write-Host '==> [2/3] Syncing frontend dist to server\web\dist'
New-Item -ItemType Directory -Force -Path $EmbedDir | Out-Null
Get-ChildItem -LiteralPath $EmbedDir -Force | Where-Object { $_.Name -ne '.gitkeep' } | Remove-Item -Recurse -Force
Copy-Item -Path (Join-Path $FrontDir 'dist\*') -Destination $EmbedDir -Recurse -Force

Write-Host '==> [3/3] Building Go binary with embedded frontend'
Push-Location $ServerDir
try {
    $TargetGoos = if ($env:GOOS) { $env:GOOS } else { (& go env GOOS).Trim() }
    $Extension = if ($TargetGoos -eq 'windows') { '.exe' } else { '' }
    $OutputPath = if ($env:OUTPUT) { $env:OUTPUT } else { Join-Path $ServerDir "blog-server$Extension" }
    $env:CGO_ENABLED = '0'
    go build -trimpath -o $OutputPath .
    if ($LASTEXITCODE -ne 0) { throw 'go build failed' }
    Write-Host "Build complete: $OutputPath (frontend embedded)"
} finally {
    Pop-Location
}
