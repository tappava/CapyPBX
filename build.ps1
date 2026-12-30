# Builds CapyPBX on Windows.
#   .\build.ps1             tests + Windows build to bin\capypbx.exe and the portable
#                           package bin\CapyPBX-<version>-windows-x64.zip
#   .\build.ps1 -SkipTests  build only
#   .\build.ps1 -All        also Linux and macOS builds
#   .\build.ps1 -Sign -CertThumbprint <sha1>
#                           sign the .exe with a code signing certificate from the
#                           certificate store (needs signtool from the Windows SDK)
param(
    [switch]$SkipTests,
    [switch]$All,
    [switch]$Sign,
    [string]$CertThumbprint = $env:TFA_CERT_THUMBPRINT,
    [string]$TimestampUrl = "http://timestamp.digicert.com"
)
$ErrorActionPreference = "Stop"
Set-Location $PSScriptRoot

# Release tags are SemVer with a leading v (v1.0.0, v1.1.0-beta.1).
$ErrorActionPreference = "Continue"   # native stderr must not stop the script (Windows PowerShell 5.1)
$version = (git describe --tags --always --dirty 2>$null)
if (-not $version) { $version = "1.0.0" }
$version = $version -replace '^v', ''
# Windows file and MSI versions only know numbers: 1.2.3-beta.1 -> 1.2.3
$numeric = if ($version -match '^(\d+)\.(\d+)\.(\d+)') { "$($Matches[1]).$($Matches[2]).$($Matches[3])" } else { "0.0.0" }
$ErrorActionPreference = "Stop"
$ldflags = "-s -w -X capypbx/internal/app.Version=$version"
$env:CGO_ENABLED = "0"

if (-not $SkipTests) {
    Write-Host "Tests ..." -ForegroundColor Cyan
    go vet ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    go test ./...
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

New-Item -ItemType Directory -Force -Path bin | Out-Null

function Build($goos, $goarch, $out) {
    Write-Host "Building $goos/$goarch -> $out" -ForegroundColor Cyan
    $env:GOOS = $goos
    $env:GOARCH = $goarch
    go build -trimpath -ldflags $ldflags -o $out ./cmd/capypbx
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

function SignFile($file) {
    if (-not $CertThumbprint) { throw "-Sign needs -CertThumbprint (or TFA_CERT_THUMBPRINT)" }
    Write-Host "Signing $file" -ForegroundColor Cyan
    signtool sign /sha1 $CertThumbprint /fd SHA256 /tr $TimestampUrl /td SHA256 /d "CapyPBX" $file
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
}

# Icon and version information of the .exe (the committed .syso files are used if this fails)
$ErrorActionPreference = "Continue"
go run github.com/tc-hib/go-winres@v0.3.3 make --in cmd/capypbx/winres/winres.json --out cmd/capypbx/rsrc --arch amd64,arm64 --product-version "$numeric.0" --file-version "$numeric.0" 2>&1 | Out-Null
if ($LASTEXITCODE -ne 0) { Write-Host "go-winres not available, using the committed resources" -ForegroundColor Yellow }
$ErrorActionPreference = "Stop"

Build "windows" "amd64" "bin\capypbx.exe"
if ($Sign) { SignFile "bin\capypbx.exe" }
# Portable package: just the program and its documentation. Data is created in .\data
# next to the .exe on the first start.
$pkgName = "CapyPBX-$version-windows-x64"
$pkgDir = Join-Path "bin" $pkgName
Remove-Item -Recurse -Force $pkgDir, "$pkgDir.zip" -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force -Path $pkgDir | Out-Null
Copy-Item "bin\capypbx.exe", README.md, CHANGELOG.md, THIRD-PARTY-LICENSES.txt -Destination $pkgDir
Copy-Item LICENSE (Join-Path $pkgDir "LICENSE.txt")
Copy-Item -Recurse docs (Join-Path $pkgDir "docs")
Compress-Archive -Path "$pkgDir\*" -DestinationPath "$pkgDir.zip"
Remove-Item -Recurse -Force $pkgDir
Write-Host "Package: $pkgDir.zip" -ForegroundColor Green
if ($All) {
    Build "linux" "amd64" "bin\capypbx-linux-amd64"
    Build "linux" "arm64" "bin\capypbx-linux-arm64"
    Build "darwin" "arm64" "bin\capypbx-macos-arm64"
}
Remove-Item Env:GOOS, Env:GOARCH -ErrorAction SilentlyContinue
Write-Host "Done ($version). Start with: .\bin\capypbx.exe" -ForegroundColor Green
