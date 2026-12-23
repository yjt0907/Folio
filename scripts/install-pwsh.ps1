<#
.SYNOPSIS
    Build and install Folio for Windows PowerShell 7.
.DESCRIPTION
    Compiles cmd/folio into %LocalAppData%\Programs\Folio\bin\folio-bin.exe (or folio.exe),
    adds it to the current user's PATH, and optionally installs the cd-on-exit PowerShell 7 function.
#>
param(
    [switch]$SkipProfile
)

$ErrorActionPreference = 'Stop'

$scriptDir = $PSScriptRoot
$repoRoot = Split-Path -Parent $scriptDir
$prebuiltExe = Join-Path $scriptDir 'folio.exe'
$installDir = Join-Path $env:LOCALAPPDATA 'Programs\Folio\bin'
$exePath = Join-Path $installDir 'folio.exe'

New-Item -ItemType Directory -Force -Path $installDir | Out-Null

if (Test-Path -LiteralPath $prebuiltExe) {
    Write-Host "[1/3] Installing prebuilt Folio binary..." -ForegroundColor Cyan
    Copy-Item -LiteralPath $prebuiltExe -Destination $exePath -Force
} elseif (Test-Path -LiteralPath (Join-Path $repoRoot 'cmd\folio\main.go')) {
    $goExe = (Get-Command go -ErrorAction SilentlyContinue)?.Source
    if (-not $goExe -and (Test-Path 'C:\Program Files\Go\bin\go.exe')) {
        $goExe = 'C:\Program Files\Go\bin\go.exe'
    }
    if (-not $goExe) {
        throw "Go toolchain not found in PATH."
    }

    Write-Host "[1/3] Building Folio from source..." -ForegroundColor Cyan
    Push-Location $repoRoot
    try {
        & $goExe build -ldflags="-s -w" -o $exePath ./cmd/folio
        if ($LASTEXITCODE -ne 0) {
            throw "go build failed with exit code $LASTEXITCODE"
        }
    } finally {
        Pop-Location
    }
} else {
    throw "Neither prebuilt folio.exe nor source tree found."
}
Write-Host "      Installed: $exePath" -ForegroundColor Green

Write-Host "[2/3] Ensuring User PATH contains $installDir..." -ForegroundColor Cyan
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$parts = ($userPath -split ';') | Where-Object { $_ -ne '' }
if ($parts -notcontains $installDir) {
    $newPath = ($parts + $installDir) -join ';'
    [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
    $env:Path = "$installDir;$env:Path"
    Write-Host "      Added to User PATH." -ForegroundColor Green
} else {
    Write-Host "      Already in User PATH." -ForegroundColor DarkGray
}

if (-not $SkipProfile) {
    Write-Host "[3/3] PowerShell 7 cd-on-exit integration..." -ForegroundColor Cyan
    $markerStart = '# >>> folio shell integration >>>'
    $markerEnd   = '# <<< folio shell integration <<<'
    $escapedExe = $exePath.Replace("'", "''")
    $snippet = @"
$markerStart
function folio {
    `$tmp = [System.IO.Path]::GetTempFileName()
    try {
        & '$escapedExe' --cwd-file "`$tmp" @args
        if (Test-Path -LiteralPath `$tmp) {
            `$raw = Get-Content -Raw -LiteralPath `$tmp -ErrorAction SilentlyContinue
            if (-not [string]::IsNullOrWhiteSpace(`$raw)) {
                `$dest = `$raw.Trim()
                if (Test-Path -LiteralPath `$dest) {
                    Set-Location -LiteralPath `$dest
                }
            }
        }
    } finally {
        Remove-Item -Force -ErrorAction SilentlyContinue -LiteralPath `$tmp
    }
}
$markerEnd
"@

    $profilePath = $PROFILE
    $profileDir = Split-Path -Parent $profilePath
    New-Item -ItemType Directory -Force -Path $profileDir | Out-Null
    if (-not (Test-Path $profilePath)) {
        New-Item -ItemType File -Force -Path $profilePath | Out-Null
    }
    $existing = Get-Content -Raw -Path $profilePath
    $blockPattern = '(?s)' + [regex]::Escape($markerStart) + '.*?' + [regex]::Escape($markerEnd)
    if ($existing -and ($existing -match $blockPattern)) {
        $updated = [regex]::Replace($existing, $blockPattern, [System.Text.RegularExpressions.MatchEvaluator]{ param($m) $snippet })
        Set-Content -Path $profilePath -Value $updated -NoNewline
        Write-Host "      Updated cd-on-exit function in $profilePath" -ForegroundColor Green
    } else {
        Add-Content -Path $profilePath -Value "`r`n$snippet"
        Write-Host "      Installed cd-on-exit function into $profilePath" -ForegroundColor Green
    }
}

Write-Host "`nDone! Restart PowerShell 7 (or run '. `$PROFILE') and type 'folio'." -ForegroundColor Green
