<#
.SYNOPSIS
  Builds "Dashboard Fibocom FM350 GL.exe": one self-contained Windows
  executable (no CGO, every library, the web UI and the modem driver embedded).

.DESCRIPTION
  The build is reproducible: in a clean git checkout the program carries the
  time and the id of the commit, not the time of the build. The same commit
  built with the same Go version gives the same SHA-256 on every PC.

.EXAMPLE
  .\build.cmd                      # vet + test + build to dist\
  .\build.cmd -SkipTests           # build only
  .\build.cmd -Version 2026.12.8   # override the version
#>
param(
  [string]$Version = '',
  [string]$Out = '',
  [switch]$SkipTests
)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

# Go toolchain (portable install in %LOCALAPPDATA%\Programs\Go is supported)
foreach ($p in @("$env:LOCALAPPDATA\Programs\Go\bin", "$env:USERPROFILE\go\bin")) {
  if ((Test-Path $p) -and ($env:PATH -notlike "*$p*")) { $env:PATH = "$p;$env:PATH" }
}
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
  throw 'Go was not found. Run tools\setup-dev.ps1 or install Go 1.27.4+ from https://go.dev/dl/'
}
$module = (Select-String -Path 'go.mod' -Pattern '^module\s+(\S+)' | Select-Object -First 1).Matches[0].Groups[1].Value

if (-not $Version) {
  $m = Select-String -Path 'internal\appinfo\appinfo.go' -Pattern 'Version\s+=\s+"([^"]+)"' | Select-Object -First 1
  $Version = $m.Matches[0].Groups[1].Value
}
$built = (Get-Date).ToUniversalTime()
$commit = 'local'
if (Get-Command git -ErrorAction SilentlyContinue) {
  # outside a git checkout (e.g. a downloaded ZIP) git writes to stderr,
  # which Windows PowerShell turns into a terminating error under 'Stop'
  $prevPref = $ErrorActionPreference
  $ErrorActionPreference = 'Continue'
  try {
    $c = & git rev-parse --short=12 HEAD 2>$null
    if ($LASTEXITCODE -eq 0 -and $c) {
      $commit = "$c".Trim()
      if (& git status --porcelain 2>$null) {
        $commit += '-modified' # not what the commit says: keep the real time
      } else {
        $built = [DateTimeOffset]::FromUnixTimeSeconds([long](& git log -1 --format=%ct)).UtcDateTime
      }
    }
  } catch {
  } finally {
    $ErrorActionPreference = $prevPref
  }
}
# the invariant culture: some languages write 17.28.00 instead of 17:28:00
$buildTime = $built.ToString('yyyy-MM-ddTHH:mm:ssZ', [Globalization.CultureInfo]::InvariantCulture)
$parts = @($Version -split '[^0-9]+' | Where-Object { $_ -ne '' } | Select-Object -First 4)
while ($parts.Count -lt 4) { $parts += '0' }
$fileVersion = $parts -join '.'

Write-Host "==> Dashboard Fibocom FM350 GL $Version ($fileVersion, $commit)" -ForegroundColor Cyan

# Windows resources: icon, manifest (asInvoker, PerMonitorV2, common
# controls v6, long paths) and version information
if (-not (Get-Command go-winres -ErrorAction SilentlyContinue)) {
  Write-Host '==> installing go-winres...'
  go install github.com/tc-hib/go-winres@v0.3.3
  if ($LASTEXITCODE -ne 0) { throw 'go-winres could not be installed' }
}
go-winres make --in winres\winres.json --out rsrc --arch amd64 --file-version $fileVersion --product-version $fileVersion
if ($LASTEXITCODE -ne 0) { throw 'go-winres failed' }

$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'

if (-not $SkipTests) {
  Write-Host '==> go vet'
  go vet ./...
  if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
  Write-Host '==> go test'
  go test ./...
  if ($LASTEXITCODE -ne 0) { throw 'tests failed' }
}

if (-not $Out) { $Out = Join-Path $root 'dist\Dashboard Fibocom FM350 GL.exe' }
New-Item -ItemType Directory -Force -Path (Split-Path -Parent $Out) | Out-Null
# -w drops DWARF debug data only. The Go symbol table is kept (no -s) so the
# binary stays transparent to antivirus engines and analysts; nothing is
# packed, compressed or obfuscated.
$info = "$module/internal/appinfo"
$ld = "-w -H windowsgui -X $info.Version=$Version -X $info.BuildTime=$buildTime -X $info.Commit=$commit"
Write-Host '==> go build'
go build -trimpath -buildvcs=false -ldflags $ld -o $Out .
if ($LASTEXITCODE -ne 0) { throw 'build failed' }

# Optional Authenticode signing - the most effective way to avoid antivirus
# false positives. Set ONE of:
#   FM350_SIGN_PFX (+ FM350_SIGN_PASSWORD)   path to a code-signing .pfx
#   FM350_SIGN_THUMBPRINT                     certificate in the user store
# FM350_SIGN_TIMESTAMP overrides the RFC 3161 timestamp server.
if ($env:FM350_SIGN_PFX -or $env:FM350_SIGN_THUMBPRINT) {
  $signtool = Get-Command signtool.exe -ErrorAction SilentlyContinue
  if (-not $signtool) {
    $kit = Get-ChildItem "${env:ProgramFiles(x86)}\Windows Kits\10\bin\*\x64\signtool.exe" -ErrorAction SilentlyContinue | Sort-Object FullName -Descending | Select-Object -First 1
    if ($kit) { $signtool = $kit.FullName } else { throw 'signtool.exe not found (install the Windows SDK)' }
  } else { $signtool = $signtool.Source }
  $ts = if ($env:FM350_SIGN_TIMESTAMP) { $env:FM350_SIGN_TIMESTAMP } else { 'http://timestamp.digicert.com' }
  $signArgs = @('sign', '/fd', 'SHA256', '/tr', $ts, '/td', 'SHA256', '/d', 'Dashboard Fibocom FM350 GL')
  if ($env:FM350_SIGN_PFX) {
    $signArgs += @('/f', $env:FM350_SIGN_PFX)
    if ($env:FM350_SIGN_PASSWORD) { $signArgs += @('/p', $env:FM350_SIGN_PASSWORD) }
  } else {
    $signArgs += @('/sha1', $env:FM350_SIGN_THUMBPRINT)
  }
  Write-Host '==> signtool sign'
  & $signtool @signArgs $Out
  if ($LASTEXITCODE -ne 0) { throw 'signing failed' }
}

$f = Get-Item $Out
$hash = (Get-FileHash $Out -Algorithm SHA256).Hash
Set-Content -Path ($Out + '.sha256.txt') -Value ("$hash  " + (Split-Path -Leaf $Out)) -Encoding ascii
Write-Host ''
Write-Host "Done   : $($f.FullName)" -ForegroundColor Green
Write-Host ("Size   : {0:N1} MB" -f ($f.Length / 1MB))
Write-Host "SHA-256: $hash"
