param(
    [switch]$SkipInstaller,
    [string]$Makensis = ""
)
$ErrorActionPreference = "Stop"
$Version = "0.6.0-rc1"
$Root = Split-Path -Parent $PSScriptRoot
$OldGOOS = $env:GOOS
$OldGOARCH = $env:GOARCH
$OldCGO = $env:CGO_ENABLED
$OldBLE = $env:DIPDESK_NO_BLE
function Check-Exit([string]$Task) {
    if ($LASTEXITCODE -ne 0) { throw "$Task failed (exit $LASTEXITCODE)" }
}
Push-Location $Root
try {
    # Corresponding source must match the binary.
    & git diff --quiet HEAD
    if ($LASTEXITCODE -ne 0) { throw "Commit tracked changes before packaging." }
    $env:DIPDESK_NO_BLE = "1"
    & go test . -count=1
    Check-Exit "Tests"
    & go vet .
    Check-Exit "Vet"
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    $Dist = Join-Path $Root "dist"
    New-Item -ItemType Directory -Force $Dist | Out-Null
    $Exe = Join-Path $Dist "DipDesk-RF-Toolbox.exe"
    & go build -trimpath '-ldflags=-H=windowsgui' -o $Exe .
    Check-Exit "Windows build"
    $Stem = "DipDesk-RF-Toolbox-$Version"
    $Zip = Join-Path $Dist "$Stem-Windows.zip"
    $Source = Join-Path $Dist "$Stem-Source.zip"
    $Manifest = Join-Path $Dist "SHA256SUMS.txt"
    $Stage = Join-Path $Dist "rf-toolbox-stage"
    if (Test-Path $Stage) { Remove-Item -Recurse -Force $Stage }
    New-Item -ItemType Directory -Force $Stage | Out-Null
    Copy-Item $Exe $Stage
    Copy-Item LICENSE (Join-Path $Stage "LICENSE.txt")
    Copy-Item README.md (Join-Path $Stage "README.txt")
    Copy-Item docs/RF-Toolbox-RC1.md (Join-Path $Stage "RF-Toolbox-RC1.txt")
    Compress-Archive -Path "$Stage\*" -DestinationPath $Zip -Force
    Remove-Item -Recurse -Force $Stage
    & git archive --format=zip "--prefix=$Stem/" -o $Source HEAD
    Check-Exit "Source archive"
    $Assets = @($Zip, $Source)
    if (!$SkipInstaller) {
        if (!$Makensis) {
            $Cmd = Get-Command makensis.exe -ErrorAction SilentlyContinue
            if ($Cmd) { $Makensis = $Cmd.Source }
            else {
                $Candidates = @("${env:ProgramFiles(x86)}\NSIS\makensis.exe", "$env:ProgramFiles\NSIS\makensis.exe")
                $Makensis = $Candidates | Where-Object { Test-Path $_ } | Select-Object -First 1
            }
        }
        if (!$Makensis -or !(Test-Path $Makensis)) { throw "NSIS not found. Install it or use -SkipInstaller." }
        & $Makensis "-DVERSION=$Version" "installer/rf-toolbox.nsi"
        Check-Exit "NSIS"
        $Assets += Join-Path $Dist "$Stem-Setup.exe"
    }
    $Assets | ForEach-Object {
        $Hash = (Get-FileHash -Algorithm SHA256 $_).Hash.ToLowerInvariant()
        "$Hash  $([System.IO.Path]::GetFileName($_))"
    } | Set-Content -Encoding ascii $Manifest
    Write-Host "Release candidate artifacts: $Dist"
} finally {
    $env:GOOS = $OldGOOS
    $env:GOARCH = $OldGOARCH
    $env:CGO_ENABLED = $OldCGO
    $env:DIPDESK_NO_BLE = $OldBLE
    Pop-Location
}
