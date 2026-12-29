[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$ServerJar,
    [Parameter(Mandatory)][string]$JdkHome,
    [Parameter(Mandatory)][string]$OutputJar
)

& (Join-Path $PSScriptRoot 'build-golemagent-java.ps1') -Target pnx @PSBoundParameters
