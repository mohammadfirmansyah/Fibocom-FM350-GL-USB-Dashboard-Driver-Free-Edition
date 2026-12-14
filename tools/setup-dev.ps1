<#
.SYNOPSIS
  Prepares a PC for building Dashboard Fibocom FM350 GL.

.DESCRIPTION
  - Installs Go (portable, without administrator rights) when it is missing or
    older than go.mod asks for, and checks the SHA-256 that go.dev publishes.
  - Adds Go to the PATH of the current user.
  - Installs go-winres (icon, manifest and version information of the .exe).
  - Installs the Microsoft Edge WebView2 Runtime when it is missing.
  - Downloads the Go modules, so that later builds work offline.

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File tools\setup-dev.ps1
#>
[CmdletBinding()]
param(
    [string] $GoInstallDir = (Join-Path $env:LOCALAPPDATA 'Programs\Go'),
    [string] $MinGoVersion = ''  # empty = the version in the "go" line of go.mod
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$AppDir = Split-Path -Parent $PSScriptRoot
if (-not $MinGoVersion) {
    $m = Select-String -Path (Join-Path $AppDir 'go.mod') -Pattern '^go\s+(\d+\.\d+(\.\d+)?)' | Select-Object -First 1
    $MinGoVersion = if ($m) { $m.Matches[0].Groups[1].Value } else { '1.27.4' }
}

function Write-Step([string] $msg) { Write-Host "==> $msg" -ForegroundColor Cyan }
function Write-Ok([string] $msg) { Write-Host "    [OK] $msg" -ForegroundColor Green }
function Write-Note([string] $msg) { Write-Host "    [!] $msg" -ForegroundColor Yellow }

function Get-GoVersion {
    $go = Get-Command go -ErrorAction SilentlyContinue
    if (-not $go) {
        $candidate = Join-Path $GoInstallDir 'bin\go.exe'
        if (Test-Path $candidate) { $go = Get-Item $candidate } else { return $null }
    }
    $path = if ($go.Source) { $go.Source } else { $go.FullName }
    $out = & $path version 2>$null
    if ($out -match 'go(\d+\.\d+(\.\d+)?)') {
        return [pscustomobject]@{ Path = $path; Version = [version]($Matches[1] + $(if ($Matches[2]) { '' } else { '.0' })) }
    }
    return $null
}

function Add-UserPath([string] $dir) {
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    if (-not $userPath) { $userPath = '' }
    $parts = $userPath -split ';' | Where-Object { $_ }
    if ($parts -notcontains $dir) {
        [Environment]::SetEnvironmentVariable('Path', (($parts + $dir) -join ';'), 'User')
        Write-Ok "added to the user's PATH: $dir"
    }
    if (($env:Path -split ';') -notcontains $dir) { $env:Path = "$dir;$env:Path" }
}

# ---------------------------------------------------------------- Go toolchain
Write-Step 'Looking for Go'
$goInfo = Get-GoVersion
if ($goInfo -and $goInfo.Version -ge [version]$MinGoVersion) {
    Write-Ok "Go $($goInfo.Version) found: $($goInfo.Path)"
}
else {
    Write-Step 'Downloading the latest stable Go from go.dev'
    $releases = Invoke-RestMethod -UseBasicParsing -Uri 'https://go.dev/dl/?mode=json' -TimeoutSec 60
    $stable = $releases | Where-Object { $_.stable } | Select-Object -First 1
    $file = $stable.files | Where-Object { $_.os -eq 'windows' -and $_.arch -eq 'amd64' -and $_.kind -eq 'archive' } | Select-Object -First 1
    if (-not $file) { throw 'go.dev lists no Go archive for windows-amd64.' }

    $tmp = Join-Path $env:TEMP $file.filename
    Invoke-WebRequest -UseBasicParsing -Uri "https://go.dev/dl/$($file.filename)" -OutFile $tmp -TimeoutSec 600
    $hash = (Get-FileHash -Algorithm SHA256 $tmp).Hash.ToLowerInvariant()
    if ($hash -ne $file.sha256.ToLowerInvariant()) { Remove-Item $tmp -Force; throw "The SHA-256 of the Go archive does not match ($hash)." }
    Write-Ok "$($file.filename) downloaded, SHA-256 correct"

    $parent = Split-Path -Parent $GoInstallDir
    New-Item -ItemType Directory -Force $parent | Out-Null
    if (Test-Path $GoInstallDir) { Remove-Item -Recurse -Force $GoInstallDir }
    $extractTo = Join-Path $parent ('go-extract-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Force $extractTo | Out-Null
    $tar = Get-Command tar.exe -ErrorAction SilentlyContinue
    if ($tar) { & $tar.Source -xf $tmp -C $extractTo } else {
        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [System.IO.Compression.ZipFile]::ExtractToDirectory($tmp, $extractTo)
    }
    Move-Item (Join-Path $extractTo 'go') $GoInstallDir
    Remove-Item -Recurse -Force $extractTo, $tmp
    Write-Ok "Go $($stable.version) installed in $GoInstallDir"
}

Add-UserPath (Join-Path $GoInstallDir 'bin')
$goBin = Join-Path $env:USERPROFILE 'go\bin'
New-Item -ItemType Directory -Force $goBin | Out-Null
Add-UserPath $goBin
$goInfo = Get-GoVersion
$go = $goInfo.Path
& $go env -w GOTOOLCHAIN=local | Out-Null
Write-Ok ("in use: " + (& $go version))

# ---------------------------------------------------------------- go-winres
Write-Step 'Looking for go-winres'
if (-not (Get-Command go-winres -ErrorAction SilentlyContinue)) {
    & $go install github.com/tc-hib/go-winres@v0.3.3
    if ($LASTEXITCODE -ne 0) { throw 'go-winres could not be installed.' }
}
Write-Ok 'go-winres is ready'

# ---------------------------------------------------------------- WebView2
Write-Step 'Looking for the Microsoft Edge WebView2 Runtime'
$wv2Keys = @(
    'HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
    'HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
    'HKCU:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
)
$wv2 = $wv2Keys | ForEach-Object { Get-ItemProperty $_ -ErrorAction SilentlyContinue } | Where-Object { $_.pv -and $_.pv -ne '0.0.0.0' } | Select-Object -First 1
if ($wv2) {
    Write-Ok "WebView2 Runtime $($wv2.pv) is installed"
}
else {
    Write-Note 'The WebView2 Runtime is missing; installing it from Microsoft...'
    $boot = Join-Path $env:TEMP 'MicrosoftEdgeWebview2Setup.exe'
    Invoke-WebRequest -UseBasicParsing -Uri 'https://go.microsoft.com/fwlink/p/?LinkId=2124703' -OutFile $boot -TimeoutSec 300
    Start-Process -FilePath $boot -ArgumentList '/silent', '/install' -Wait
    Write-Ok 'WebView2 Runtime installed'
}

# ---------------------------------------------------------------- Dependencies
if (Test-Path (Join-Path $AppDir 'go.mod')) {
    Write-Step 'Downloading the Go modules'
    Push-Location $AppDir
    try {
        & $go mod download
        if ($LASTEXITCODE -ne 0) { throw 'go mod download failed.' }
        Write-Ok 'The modules are in the Go module cache; later builds work offline'
    }
    finally { Pop-Location }
}

Write-Host ''
Write-Host 'Everything is ready. Run build.cmd to build "Dashboard Fibocom FM350 GL.exe".' -ForegroundColor Green
