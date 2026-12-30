[CmdletBinding()]
param(
    [Parameter(Mandatory)][ValidateSet('pnx', 'nukkit', 'nukkit-mot', 'nukkit-petteri', 'lumi', 'cloudburst', 'allay')][string]$Target,
    [Parameter(Mandatory)][string]$ServerJar,
    [Parameter(Mandatory)][string]$JdkHome,
    [Parameter(Mandatory)][string]$OutputJar
)

$ErrorActionPreference = 'Stop'
$server = (Resolve-Path -LiteralPath $ServerJar).Path
$jdk = (Resolve-Path -LiteralPath $JdkHome).Path
$javaSuffix = if ($IsWindows) { '.exe' } else { '' }
$output = [IO.Path]::GetFullPath($OutputJar)
if (Test-Path -LiteralPath $output) { throw "Output already exists: $output" }
$parent = [IO.Path]::GetDirectoryName($output)
[IO.Directory]::CreateDirectory($parent) | Out-Null

$targets = @{
    pnx = @{ Revision = '64b5204606ac803d2289c6b04a067c99c2fb0868'; Release = '25'; Name = 'GolemAgentPNX' }
    nukkit = @{ Revision = 'b8ab2390cd3864957acabdadbe5894ca76d25290'; Release = '17'; Name = 'GolemAgentNukkit' }
    'nukkit-mot' = @{ Revision = '9dcdc9a1aaa8eb4b74a424810ef4c77c85bab7f2'; Release = '17'; Name = 'GolemAgentNukkitMOT' }
    'nukkit-petteri' = @{ Revision = 'c8fce8753547291e6084352d12739a0719551b4a'; Release = '17'; Name = 'GolemAgentNukkitPetteri' }
    lumi = @{ Revision = '915d27295eb16793823b7fa36d278fa768b22168'; Release = '21'; Name = 'GolemAgentLumi' }
    cloudburst = @{ Revision = '1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9'; Release = '25'; Name = 'GolemAgentCloudburst' }
    allay = @{ Revision = '54744934c6be419cdb379778ad7fd231ef9a0f2d'; Release = '21'; Name = 'GolemAgentAllay' }
}
$targetInfo = $targets[$Target]

# Check the server's build stamp before compiling against its API.
$zip = [IO.Compression.ZipFile]::OpenRead($server)
try {
    $entry = $zip.GetEntry('git.properties')
    if ($null -eq $entry) { throw 'Server JAR has no git.properties' }
    $reader = [IO.StreamReader]::new($entry.Open())
    try { $properties = $reader.ReadToEnd() } finally { $reader.Dispose() }
    $revisionPattern = '(?m)^git\.commit\.id=' + [regex]::Escape($targetInfo.Revision) + '\r?$'
    if ($properties -notmatch $revisionPattern -or $properties -notmatch '(?m)^git\.dirty=false\r?$') {
        throw "Use a clean $Target build at $($targetInfo.Revision)"
    }
} finally { $zip.Dispose() }

$stage = [IO.Path]::GetFullPath((Join-Path $parent ('.golem-java-' + [guid]::NewGuid().ToString('N'))))
$classes = Join-Path $stage 'classes'
[IO.Directory]::CreateDirectory($classes) | Out-Null
try {
    $source = Join-Path $PSScriptRoot "../integrations/golemagent-$Target/src/main"
    $shared = Join-Path $PSScriptRoot '../integrations/golemagent-java/src/main/java'
    $sourcePaths = @((Join-Path $source 'java'), $shared)
    if ($Target -in @('nukkit', 'nukkit-mot', 'nukkit-petteri', 'lumi')) {
        $sourcePaths += Join-Path $PSScriptRoot '../integrations/golemagent-nukkit-common/src/main/java'
    }
    if ($Target -in @('nukkit', 'nukkit-petteri')) {
        $sourcePaths += Join-Path $PSScriptRoot '../integrations/golemagent-nukkit-common/src/nukkit/java'
    }
    if ($Target -in @('nukkit', 'nukkit-mot', 'nukkit-petteri')) {
        $sourcePaths += Join-Path $PSScriptRoot '../integrations/golemagent-nukkit-common/src/legacy/java'
    }
    $files = @(Get-ChildItem -LiteralPath $sourcePaths -Recurse -Filter '*.java' |
        Sort-Object FullName | Select-Object -ExpandProperty FullName)
    if ($files.Count -eq 0) { throw 'No Java sources found' }
    & (Join-Path $jdk ("bin/javac" + $javaSuffix)) --release $targetInfo.Release -proc:none -encoding UTF-8 -classpath $server -d $classes @files
    if ($LASTEXITCODE -ne 0) { throw 'Java compilation failed' }
    if ($Target -eq 'allay') {
        Copy-Item -LiteralPath (Join-Path $source 'resources/plugin.json') -Destination $classes
    } elseif ($Target -ne 'cloudburst') {
        Copy-Item -LiteralPath (Join-Path $source 'resources/plugin.yml') -Destination $classes
    }
    $built = Join-Path $stage ($targetInfo.Name + '.jar')
    & (Join-Path $jdk ("bin/jar" + $javaSuffix)) --create --no-manifest --date=2020-01-01T00:00:00Z --file $built -C $classes .
    if ($LASTEXITCODE -ne 0) { throw 'JAR packaging failed' }
    [IO.File]::Move($built, $output)
    Write-Output "Built $output"
    Get-FileHash -LiteralPath $output -Algorithm SHA256
} finally {
    $resolved = [IO.Path]::GetFullPath($stage)
    $prefix = [IO.Path]::GetFullPath($parent).TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
    if (!$resolved.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase) -or
        [IO.Path]::GetFileName($resolved) -notmatch '^\.golem-java-[0-9a-f]{32}$') {
        throw 'Unexpected staging path'
    }
    if (Test-Path -LiteralPath $resolved) { Remove-Item -LiteralPath $resolved -Recurse -Force }
}
