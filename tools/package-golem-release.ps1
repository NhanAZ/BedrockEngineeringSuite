[CmdletBinding()]
param([string]$OutputDirectory = "bin/golem-release")

$ErrorActionPreference = "Stop"
$PSNativeCommandUseErrorActionPreference = $true
Set-StrictMode -Version Latest
$project = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$output = [IO.Path]::GetFullPath($OutputDirectory, $project)
[IO.Directory]::CreateDirectory($output) | Out-Null
$names = @("Golem.phar", "GolemAgent.phar", "GolemAgent-source.zip", "GolemAgent-SHA256SUMS.txt")
foreach ($name in $names) {
    if (Test-Path -LiteralPath (Join-Path $output $name)) { throw "Output already exists: $name" }
}
$stage = [IO.Path]::GetFullPath((Join-Path $output (".golem-stage-" + [guid]::NewGuid().ToString("N"))))
[IO.Directory]::CreateDirectory($stage) | Out-Null
try {
    $plugins = Join-Path $stage "plugins"
    $build = Join-Path $stage "build"
    & (Join-Path $PSScriptRoot "build-golemagent.ps1") -WorkDirectory $build -OutputDirectory $plugins
    $runtime = Join-Path $build "runtime"
    $source = Join-Path $plugins "GolemAgent-source.zip"
    & php (Join-Path $project "integrations/golemagent/package-source.php") $runtime $source
    $unpacked = Join-Path $stage "source"
    Expand-Archive -LiteralPath $source -DestinationPath $unpacked
    $rebuilt = Join-Path $stage "rebuilt"
    [IO.Directory]::CreateDirectory($rebuilt) | Out-Null
    $adapter = Join-Path $unpacked "integrations/golemagent"
    & php -d phar.readonly=0 (Join-Path $adapter "build-runtime.php") (Join-Path $unpacked "runtime") (Join-Path $rebuilt "Golem.phar")
    & php -d phar.readonly=0 (Join-Path $adapter "build.php") (Join-Path $rebuilt "GolemAgent.phar")
    & php (Join-Path $adapter "tests/runtime-package.php") (Join-Path $rebuilt "Golem.phar")
    & php (Join-Path $adapter "tests/package.php") (Join-Path $rebuilt "GolemAgent.phar")
    foreach ($name in $names[0..1]) {
        $original = (Get-FileHash -LiteralPath (Join-Path $plugins $name) -Algorithm SHA256).Hash
        $rebuild = (Get-FileHash -LiteralPath (Join-Path $rebuilt $name) -Algorithm SHA256).Hash
        if ($original -ne $rebuild) { throw "Source rebuild differs: $name" }
    }
    $sums = foreach ($name in $names[0..2]) {
        $hash = (Get-FileHash -LiteralPath (Join-Path $plugins $name) -Algorithm SHA256).Hash.ToLowerInvariant()
        "$hash  $name"
    }
    [IO.File]::WriteAllLines((Join-Path $plugins $names[3]), $sums, [Text.UTF8Encoding]::new($false))
    foreach ($name in $names) {
        Copy-Item -LiteralPath (Join-Path $plugins $name) -Destination (Join-Path $output $name)
    }
    Write-Host "Verified Golem release artifacts in $output"
} finally {
    # Remove only the fresh stage directly under the selected output directory.
    if ([IO.Path]::GetDirectoryName($stage) -ne $output -or
        [IO.Path]::GetFileName($stage) -notmatch '^\.golem-stage-[0-9a-f]{32}$') {
        throw "Refusing to remove an unexpected staging path."
    }
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
}
