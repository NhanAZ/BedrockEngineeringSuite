[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Directory,
    [ValidateSet('pmmp', 'axolotl')][string]$Target = 'pmmp'
)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$destination = [IO.Path]::GetFullPath($Directory)
if (Test-Path -LiteralPath $destination) { throw 'Choose a new preparation directory.' }
$targets = Get-Content -Raw (Join-Path $root 'examples/golem-ci/targets.json') | ConvertFrom-Json -AsHashtable
$spec = $targets[$Target]

function Invoke-CiPreparationCommand {
    param([string]$Executable, [string[]]$Arguments)
    & $Executable @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Executable failed with exit code $LASTEXITCODE." }
}

New-Item -ItemType Directory -Path $destination | Out-Null
$server = Join-Path $destination 'server-source'
New-Item -ItemType Directory -Path $server | Out-Null
Invoke-CiPreparationCommand git @('-C', $server, 'init', '-q')
Invoke-CiPreparationCommand git @('-C', $server, 'remote', 'add', 'origin', $spec.repository)
Invoke-CiPreparationCommand git @('-C', $server, 'fetch', '--depth=1', 'origin', $spec.revision)
Invoke-CiPreparationCommand git @('-C', $server, 'checkout', '--detach', 'FETCH_HEAD')
$revision = (& git -C $server rev-parse HEAD).Trim()
if ($LASTEXITCODE -ne 0 -or $revision -ne $spec.revision) { throw 'Server revision mismatch.' }
Push-Location $server
try {
    Invoke-CiPreparationCommand composer @('install', '--no-dev', '--classmap-authoritative', '--no-scripts', '--no-interaction', '--prefer-dist', '--ignore-platform-reqs')
    Invoke-CiPreparationCommand php @('-d', 'phar.readonly=0', 'build/server-phar.php', '--git', $revision, '--build', '9999')
} finally {
    Pop-Location
}
Invoke-CiPreparationCommand pwsh @('-NoProfile', '-File', (Join-Path $root 'tools/build-golemagent.ps1'),
    '-WorkDirectory', (Join-Path $destination 'golem-build'), '-OutputDirectory', (Join-Path $destination 'plugins'))
Write-Host "Prepared $Target in $destination"
