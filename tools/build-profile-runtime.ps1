[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet("1.26.60", "1.26.61", "1.26.62", "1.26.66")][string]$GameVersion,
    [Parameter(Mandatory)][string]$WorkDirectory,
    [Parameter(Mandatory)][string]$OutputDirectory,
    [string]$SigningKey
)

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true
Set-StrictMode -Version Latest
$project = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$decoderRevision = switch ($GameVersion) {
    "1.26.60" { "b1ae00c268e1112b16c5f3b9478a7f34f050a93d" }
    "1.26.61" { "b1ae00c268e1112b16c5f3b9478a7f34f050a93d" }
    "1.26.62" { "919edf3437f1631fb010097da465478760928207" }
    "1.26.66" { "aebfc773f19cb8f5ec2053dd1768327b3a7b744f" }
}
$workRoot = (Resolve-Path -LiteralPath $WorkDirectory).Path
$output = [IO.Path]::GetFullPath($OutputDirectory)
if (Test-Path -LiteralPath $output) {
    throw "The output directory must not exist."
}
if ($SigningKey) {
    $SigningKey = (Resolve-Path -LiteralPath $SigningKey).Path
}

Push-Location $project
try {
    if (git status --porcelain --untracked-files=normal) {
        throw "Profile runtimes require a clean source revision."
    }
    $sourceRevision = (git rev-parse HEAD).Trim()
    $resolvedDecoder = (git rev-parse "$decoderRevision^{commit}").Trim()
    if ($resolvedDecoder -ne $decoderRevision) { throw "Decoder revision is unavailable." }
    $work = Join-Path $workRoot ([Guid]::NewGuid().ToString("N"))
    New-Item -ItemType Directory -Path $work | Out-Null
    $archive = Join-Path $work "decoder.zip"
    git archive --format=zip "--output=$archive" $decoderRevision third_party/gophertunnel
    Expand-Archive -LiteralPath $archive -DestinationPath $work
    $decoder = Join-Path $work "third_party/gophertunnel"
    $info = Join-Path $decoder "minecraft/protocol/info.go"
    $text = [IO.File]::ReadAllText($info)
    $codecVersion = if ($GameVersion -eq "1.26.60") { "1.26.61" } else { $GameVersion }
    if ($text -notmatch 'CurrentProtocol = 2225' -or $text -notmatch ('CurrentVersion = "' + [regex]::Escape($codecVersion) + '"')) {
        throw "Unexpected decoder identity."
    }
    if ($GameVersion -eq "1.26.60") {
        # Mojang reports no packet changes between 1.26.60 and 1.26.61.
        $text = $text.Replace('CurrentVersion = "1.26.61"', 'CurrentVersion = "1.26.60"')
        [IO.File]::WriteAllText($info, $text, [Text.UTF8Encoding]::new($false))
    }
    $mod = Join-Path $work "runtime.mod"
    Copy-Item -LiteralPath (Join-Path $project "go.mod") -Destination $mod
    Copy-Item -LiteralPath (Join-Path $project "go.sum") -Destination (Join-Path $work "runtime.sum")
    $raknet = Join-Path $project "third_party/go-raknet"
    go mod edit "-modfile=$mod" "-replace=github.com/sandertv/gophertunnel=$decoder" "-replace=github.com/sandertv/go-raknet=$raknet"
    go test -tags bedrock2225 "-modfile=$mod" ./internal/legacyprofiletest
    New-Item -ItemType Directory -Path $output | Out-Null
    $suffix = if ($IsWindows) { ".exe" } else { "" }
    $binary = Join-Path $output "bedrock-engineering-suite$suffix"
    go build -buildvcs=true -trimpath -tags bedrock2225 "-modfile=$mod" -o $binary ./cmd/bedrock-engineering-suite
    $identity = (& $binary version) -join "`n"
    if ($identity -notmatch "Bedrock $([regex]::Escape($GameVersion)) protocol 2225") {
        throw "Built runtime reported an unexpected profile."
    }
    if ($SigningKey) {
        go run ./tools/sign-profile-runtime -binary $binary -version $GameVersion -protocol 2225 -decoder $decoderRevision -source $sourceRevision -key $SigningKey
    } else {
        Write-Host "Unsigned runtime built. Supply -SigningKey to produce an installable manifest."
    }
    Write-Host "Runtime built at $binary"
} finally {
    Pop-Location
}
