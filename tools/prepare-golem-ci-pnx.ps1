[CmdletBinding()]
param([Parameter(Mandatory)][string]$Directory, [Parameter(Mandatory)][string]$JdkHome)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$destination = [IO.Path]::GetFullPath($Directory)
$jdk = (Resolve-Path -LiteralPath $JdkHome).Path
if (Test-Path -LiteralPath $destination) { throw 'Choose a new preparation directory.' }
$revision = '64b5204606ac803d2289c6b04a067c99c2fb0868'
New-Item -ItemType Directory -Path $destination | Out-Null
$source = Join-Path $destination 'source'
New-Item -ItemType Directory -Path $source | Out-Null
function Invoke-PnxPreparation {
    param([string]$Executable, [string[]]$Arguments)
    & $Executable @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Executable failed with exit code $LASTEXITCODE." }
}
Invoke-PnxPreparation git @('-C', $source, 'init', '-q')
Invoke-PnxPreparation git @('-C', $source, 'remote', 'add', 'origin', 'https://github.com/PowerNukkitX/PowerNukkitX.git')
Invoke-PnxPreparation git @('-C', $source, 'fetch', '--depth=1', 'origin', $revision)
Invoke-PnxPreparation git @('-C', $source, 'checkout', '--detach', 'FETCH_HEAD')
$actual = (& git -C $source rev-parse HEAD).Trim()
if ($LASTEXITCODE -ne 0 -or $actual -ne $revision) { throw 'PowerNukkitX revision mismatch.' }
$previousJavaHome = $env:JAVA_HOME
$env:JAVA_HOME = $jdk
Push-Location $source
try {
    $gradle = if ($IsWindows) { '.\gradlew.bat' } else { './gradlew' }
    Invoke-PnxPreparation $gradle @('shadowJar', '--no-daemon', '--console=plain', '--max-workers=2')
} finally {
    Pop-Location
    $env:JAVA_HOME = $previousJavaHome
}
& (Join-Path $root 'tools/build-golemagent-pnx.ps1') -ServerJar (Join-Path $source 'build/powernukkitx.jar') `
    -JdkHome $jdk -OutputJar (Join-Path $destination 'GolemAgentPNX.jar')
if ($LASTEXITCODE -ne 0) { throw 'PowerNukkitX plugin build failed.' }
