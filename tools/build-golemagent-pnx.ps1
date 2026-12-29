[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$ServerJar,
    [Parameter(Mandatory)][string]$JdkHome,
    [Parameter(Mandatory)][string]$OutputJar
)

$ErrorActionPreference = 'Stop'
$server = (Resolve-Path -LiteralPath $ServerJar).Path
$jdk = (Resolve-Path -LiteralPath $JdkHome).Path
$output = [IO.Path]::GetFullPath($OutputJar)
if (Test-Path -LiteralPath $output) { throw "Output already exists: $output" }
$parent = [IO.Path]::GetDirectoryName($output)
[IO.Directory]::CreateDirectory($parent) | Out-Null

# Check the server's build stamp before compiling against its API.
$zip = [IO.Compression.ZipFile]::OpenRead($server)
try {
    $entry = $zip.GetEntry('git.properties')
    if ($null -eq $entry) { throw 'Server JAR has no git.properties' }
    $reader = [IO.StreamReader]::new($entry.Open())
    try { $properties = $reader.ReadToEnd() } finally { $reader.Dispose() }
    if ($properties -notmatch '(?m)^git\.commit\.id=64b5204606ac803d2289c6b04a067c99c2fb0868\r?$' -or
        $properties -notmatch '(?m)^git\.dirty=false\r?$') {
        throw 'Use a clean PowerNukkitX build at 64b5204606ac803d2289c6b04a067c99c2fb0868'
    }
} finally { $zip.Dispose() }

$stage = [IO.Path]::GetFullPath((Join-Path $parent ('.golem-pnx-' + [guid]::NewGuid().ToString('N'))))
$classes = Join-Path $stage 'classes'
[IO.Directory]::CreateDirectory($classes) | Out-Null
try {
    $source = Join-Path $PSScriptRoot '../integrations/golemagent-pnx/src/main'
    $files = @(Get-ChildItem -LiteralPath (Join-Path $source 'java') -Recurse -Filter '*.java' |
        Sort-Object FullName | Select-Object -ExpandProperty FullName)
    if ($files.Count -eq 0) { throw 'No Java sources found' }
    & (Join-Path $jdk 'bin/javac.exe') --release 25 -proc:none -encoding UTF-8 -classpath $server -d $classes @files
    if ($LASTEXITCODE -ne 0) { throw 'Java compilation failed' }
    Copy-Item -LiteralPath (Join-Path $source 'resources/plugin.yml') -Destination $classes
    $built = Join-Path $stage 'GolemAgentPNX.jar'
    & (Join-Path $jdk 'bin/jar.exe') --create --no-manifest --date=2020-01-01T00:00:00Z --file $built -C $classes .
    if ($LASTEXITCODE -ne 0) { throw 'JAR packaging failed' }
    [IO.File]::Move($built, $output)
    Write-Output "Built $output"
    Get-FileHash -LiteralPath $output -Algorithm SHA256
} finally {
    $resolved = [IO.Path]::GetFullPath($stage)
    $prefix = [IO.Path]::GetFullPath($parent).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    if (!$resolved.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase) -or
        [IO.Path]::GetFileName($resolved) -notmatch '^\.golem-pnx-[0-9a-f]{32}$') {
        throw 'Unexpected staging path'
    }
    if (Test-Path -LiteralPath $resolved) { Remove-Item -LiteralPath $resolved -Recurse -Force }
}
