param(
    [Parameter(Mandatory)][string]$Suite,
    [Parameter(Mandatory)][string]$Capture
)

$ErrorActionPreference = 'Stop'
$json = & $Suite verify $Capture
if ($LASTEXITCODE -ne 0) {
    throw "Capture verification failed with exit code $LASTEXITCODE."
}
$result = ($json -join "`n") | ConvertFrom-Json
@{
    capture_id = $result.capture_id
    events = $result.events
} | ConvertTo-Json -Compress
