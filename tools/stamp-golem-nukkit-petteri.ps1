[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Checkout,
    [Parameter(Mandatory)][string]$ServerJar,
    [Parameter(Mandatory)][string]$JdkHome,
    [Parameter(Mandatory)][string]$OutputJar
)

$ErrorActionPreference = 'Stop'
$revision = 'c8fce8753547291e6084352d12739a0719551b4a'
$checkoutPath = (Resolve-Path -LiteralPath $Checkout).Path
$server = (Resolve-Path -LiteralPath $ServerJar).Path
$jdk = (Resolve-Path -LiteralPath $JdkHome).Path
$output = [IO.Path]::GetFullPath($OutputJar)
if (Test-Path -LiteralPath $output) { throw "Output already exists: $output" }
$head = & git -C $checkoutPath rev-parse HEAD
if ($LASTEXITCODE -ne 0 -or $head -ne $revision) { throw 'Unexpected server checkout revision' }
$dirty = & git -C $checkoutPath status --porcelain
if ($LASTEXITCODE -ne 0 -or $dirty) { throw 'Server checkout must be clean' }

$zip = [IO.Compression.ZipFile]::OpenRead($server)
try {
    $entry = $zip.GetEntry('git.properties')
    if ($null -eq $entry) { throw 'Server JAR has no git.properties' }
    $reader = [IO.StreamReader]::new($entry.Open())
    try { $properties = $reader.ReadToEnd() } finally { $reader.Dispose() }
} finally { $zip.Dispose() }
if ($properties -notmatch '(?m)^git\.commit\.id\.abbrev=c8fce87\r?$') {
    throw 'Server JAR does not match the pinned abbreviated revision'
}
$properties = [regex]::Replace($properties, '(?m)^git\.(commit\.id|dirty)=.*\r?\n?', '')
$properties = $properties.TrimEnd() + "`n" + "git.commit.id=$revision`ngit.dirty=false`n"

$parent = [IO.Path]::GetDirectoryName($output)
[IO.Directory]::CreateDirectory($parent) | Out-Null
$stage = [IO.Path]::GetFullPath((Join-Path $parent ('.golem-stamp-' + [guid]::NewGuid().ToString('N'))))
[IO.Directory]::CreateDirectory($stage) | Out-Null
try {
    $stagedJar = Join-Path $stage 'server.jar'
    [IO.File]::Copy($server, $stagedJar)
    [IO.File]::WriteAllText((Join-Path $stage 'git.properties'), $properties, [Text.UTF8Encoding]::new($false))
    & (Join-Path $jdk 'bin/jar.exe') --update --file $stagedJar -C $stage git.properties
    if ($LASTEXITCODE -ne 0) { throw 'Cannot stamp server JAR' }
    [IO.File]::Move($stagedJar, $output)
    Write-Output "Stamped $output"
    Get-FileHash -LiteralPath $output -Algorithm SHA256
} finally {
    $resolved = [IO.Path]::GetFullPath($stage)
    $prefix = $parent.TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    if (!$resolved.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase) -or
        [IO.Path]::GetFileName($resolved) -notmatch '^\.golem-stamp-[0-9a-f]{32}$') {
        throw 'Unexpected staging path'
    }
    if (Test-Path -LiteralPath $resolved) { Remove-Item -LiteralPath $resolved -Recurse -Force }
}
