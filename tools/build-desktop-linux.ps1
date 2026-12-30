[CmdletBinding()]
param(
    [string]$Output = "bin/desktop-linux",
    [string]$ProfilePublisherKey = $env:BES_PROFILE_PUBLISHER_KEY
)

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true
Set-StrictMode -Version Latest
if (-not $IsLinux -or (go env GOARCH).Trim() -ne "amd64") {
    throw "The Linux desktop target requires Linux amd64."
}
if ($ProfilePublisherKey -and $ProfilePublisherKey -notmatch '^[0-9a-fA-F]{64}$') {
    throw "The profile publisher key must be a 32-byte hexadecimal Ed25519 public key."
}
$profileLdflags = if ($ProfilePublisherKey) { "-X github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile.PublisherKeyHex=$ProfilePublisherKey" } else { "" }
$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$dest = [IO.Path]::GetFullPath($Output, $root)
$name = "BedrockEngineeringSuite-linux-x64"
$stage = Join-Path $dest $name
$archive = Join-Path $dest "$name.tar.gz"
if ((Test-Path -LiteralPath $stage) -or (Test-Path -LiteralPath $archive)) {
    throw "Choose an output directory without an existing Linux desktop bundle."
}
[IO.Directory]::CreateDirectory($stage) | Out-Null
Push-Location $root
try {
    Push-Location (Join-Path $root "internal/viewer/web")
    try { npm run build:desktop } finally { Pop-Location }
    go build -trimpath "-ldflags=$profileLdflags" -o (Join-Path $stage "bedrock-engineering-suite") ./cmd/bedrock-engineering-suite
    go build -trimpath -o (Join-Path $stage "bedrock-pack-archive") ./cmd/bedrock-pack-archive
    Push-Location (Join-Path $root "desktop")
    $previous = $env:BDP_DESKTOP_BIN
    try {
        $env:BDP_DESKTOP_BIN = $stage
        go mod tidy -diff
        go mod verify
        go vet -tags production,webkit2_41 ./...
        go test -count=1 -tags production,webkit2_41 ./...
        go build -trimpath -tags production,webkit2_41 "-ldflags=$profileLdflags" -o (Join-Path $stage "BedrockEngineeringSuite") .
    } finally { $env:BDP_DESKTOP_BIN = $previous; Pop-Location }
    try {
        $env:BDP_DESKTOP_BIN = $stage
        node --test internal/viewer/web/desktop/commands.test.mjs
    } finally { $env:BDP_DESKTOP_BIN = $previous }
    Copy-Item -LiteralPath LICENSE,THIRD_PARTY_NOTICES.md -Destination $stage
    [IO.Directory]::CreateDirectory((Join-Path $stage "tools")) | Out-Null
    Copy-Item -LiteralPath tools/create-validation-report.ps1 -Destination (Join-Path $stage "tools")
    foreach ($package in @("./desktop", "./cmd/bedrock-engineering-suite", "./cmd/bedrock-pack-archive")) {
        $leaf = Split-Path $package -Leaf
        & ./tools/collect-third-party-licenses.ps1 -Package $package -Output (Join-Path $stage "licenses-$leaf.txt")
    }
    $launcher = Join-Path $stage "launch.sh"
    [IO.File]::WriteAllText($launcher, "#!/bin/sh`nCDPATH= cd -- `"`$(dirname -- `"`$0`")`" || exit 1`nexec ./BedrockEngineeringSuite `"`$@`"`n")
    chmod +x $launcher
    tar -C $dest -czf $archive $name
    $hash = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText("$archive.sha256", "$hash  $name.tar.gz`n")
    tar -tzf $archive
    Write-Host "Built $archive"
} finally { Pop-Location }
