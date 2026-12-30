[CmdletBinding()]
param(
    [string]$Output = "bin/desktop-macos",
    [string]$SigningIdentity = "-",
    [string]$ProfilePublisherKey = $env:BES_PROFILE_PUBLISHER_KEY
)

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true
Set-StrictMode -Version Latest
if (-not $IsMacOS -or (go env GOARCH).Trim() -ne "arm64") {
    throw "The macOS desktop target requires Apple Silicon."
}
if ($ProfilePublisherKey -and $ProfilePublisherKey -notmatch '^[0-9a-fA-F]{64}$') {
    throw "The profile publisher key must be a 32-byte hexadecimal Ed25519 public key."
}
$profileLdflags = if ($ProfilePublisherKey) { "-X github.com/NhanAZ/BedrockEngineeringSuite/internal/bedrockprofile.PublisherKeyHex=$ProfilePublisherKey" } else { "" }
$root = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$dest = [IO.Path]::GetFullPath($Output, $root)
$app = Join-Path $dest "BedrockEngineeringSuite.app"
$archive = Join-Path $dest "BedrockEngineeringSuite-macos-arm64.zip"
if ((Test-Path -LiteralPath $app) -or (Test-Path -LiteralPath $archive)) {
    throw "Choose an output directory without an existing macOS desktop bundle."
}
$contents = Join-Path $app "Contents"
$bin = Join-Path $contents "MacOS"
$resources = Join-Path $contents "Resources"
[IO.Directory]::CreateDirectory($bin) | Out-Null
[IO.Directory]::CreateDirectory($resources) | Out-Null
Push-Location $root
try {
    Push-Location (Join-Path $root "internal/viewer/web")
    try { npm run build:desktop } finally { Pop-Location }
    go build -trimpath "-ldflags=$profileLdflags" -o (Join-Path $bin "bedrock-engineering-suite") ./cmd/bedrock-engineering-suite
    go build -trimpath -o (Join-Path $bin "bedrock-pack-archive") ./cmd/bedrock-pack-archive
    [IO.Directory]::CreateDirectory((Join-Path $resources "tools")) | Out-Null
    Copy-Item -LiteralPath tools/create-validation-report.ps1 -Destination (Join-Path $resources "tools")
    $previous = $env:BDP_DESKTOP_BIN
    Push-Location (Join-Path $root "desktop")
    try {
        $env:BDP_DESKTOP_BIN = $bin
        go mod tidy -diff
        go mod verify
        go vet -tags production ./...
        go test -count=1 -tags production ./...
        go build -trimpath -tags production "-ldflags=$profileLdflags" -o (Join-Path $bin "BedrockEngineeringSuite") .
    } finally { $env:BDP_DESKTOP_BIN = $previous; Pop-Location }
    $previous = $env:BDP_DESKTOP_BIN
    try {
        $env:BDP_DESKTOP_BIN = $bin
        node --test internal/viewer/web/desktop/commands.test.mjs
    } finally { $env:BDP_DESKTOP_BIN = $previous }
    Copy-Item -LiteralPath desktop/macos/Info.plist -Destination $contents
    plutil -lint (Join-Path $contents "Info.plist")
    Copy-Item -LiteralPath LICENSE,THIRD_PARTY_NOTICES.md -Destination $resources
    foreach ($package in @("./desktop", "./cmd/bedrock-engineering-suite", "./cmd/bedrock-pack-archive")) {
        $leaf = Split-Path $package -Leaf
        & ./tools/collect-third-party-licenses.ps1 -Package $package -Output (Join-Path $resources "licenses-$leaf.txt")
    }
    $signArgs = @("--force", "--sign", $SigningIdentity)
    if ($SigningIdentity -eq "-") { $signArgs += "--timestamp=none" }
    else { $signArgs += @("--options", "runtime", "--timestamp") }
    foreach ($name in @("bedrock-engineering-suite", "bedrock-pack-archive", "BedrockEngineeringSuite")) {
        codesign @signArgs (Join-Path $bin $name)
    }
    codesign @signArgs $app
    codesign --verify --deep --strict --verbose=2 $app
    ditto -c -k --sequesterRsrc --keepParent $app $archive
    unzip -tq $archive
    $hash = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText("$archive.sha256", "$hash  $(Split-Path $archive -Leaf)`n")
    Write-Host "Built $archive"
} finally { Pop-Location }
