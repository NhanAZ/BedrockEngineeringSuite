[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string] $WorkDirectory,
    [ValidateSet(256, 4096)]
    [int] $Columns = 4096
)

$ErrorActionPreference = "Stop"
$projectRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
$parent = (Resolve-Path -LiteralPath $WorkDirectory).Path
$scratch = [IO.Path]::GetFullPath((Join-Path $parent ("world-benchmark-" + [guid]::NewGuid().ToString("N"))))
$prefix = $parent.TrimEnd([IO.Path]::DirectorySeparatorChar) + [IO.Path]::DirectorySeparatorChar
if (-not $scratch.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) {
    throw "Benchmark directory is outside the selected work directory."
}
New-Item -ItemType Directory -Path $scratch | Out-Null
$oldTemp, $oldTmp, $oldTmpDir, $oldGoTmpDir = $env:TEMP, $env:TMP, $env:TMPDIR, $env:GOTMPDIR
try {
    $temporary = Join-Path $scratch "temporary"
    New-Item -ItemType Directory -Path $temporary | Out-Null
    $env:TEMP = $temporary
    $env:TMP = $temporary
    $env:TMPDIR = $temporary
    $env:GOTMPDIR = $temporary
    $executable = Join-Path $scratch "world-benchmark.test.exe"
    Push-Location $projectRoot
    try {
        & go test -c -o $executable ./internal/bedrock
        if ($LASTEXITCODE -ne 0) { throw "Benchmark build failed." }
    } finally {
        Pop-Location
    }
    $start = [Diagnostics.ProcessStartInfo]::new($executable)
    $start.Arguments = "-test.run=^$ -test.bench=BenchmarkWorldExport/columns_$Columns -test.benchtime=1x -test.benchmem"
    $start.UseShellExecute = $false
    $start.CreateNoWindow = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $clock = [Diagnostics.Stopwatch]::StartNew()
    $process = [Diagnostics.Process]::Start($start)
    $stdout = $process.StandardOutput.ReadToEndAsync()
    $stderr = $process.StandardError.ReadToEndAsync()
    $peakMemory = 0L
    $peakDisk = 0L
    do {
        try {
            $process.Refresh()
            $peakMemory = [Math]::Max($peakMemory, $process.PeakWorkingSet64)
        } catch [InvalidOperationException] { }
        $size = (Get-ChildItem -LiteralPath $temporary -File -Recurse -ErrorAction SilentlyContinue |
            Measure-Object -Property Length -Sum).Sum
        if ($null -ne $size) { $peakDisk = [Math]::Max($peakDisk, [long]$size) }
    } while (-not $process.WaitForExit(500))
    $clock.Stop()
    $output = $stdout.GetAwaiter().GetResult()
    $errors = $stderr.GetAwaiter().GetResult()
    if ($process.ExitCode -ne 0) { throw "Benchmark failed. $output $errors" }
    [pscustomobject]@{
        columns = $Columns
        process_wall_ms = $clock.ElapsedMilliseconds
        peak_working_set_bytes = $peakMemory
        peak_temporary_bytes_sampled = $peakDisk
        sample_interval_ms = 500
        benchmark_output = $output.Trim()
        diagnostics = $errors.Trim()
    } | ConvertTo-Json
    $process.Dispose()
} finally {
    $env:TEMP, $env:TMP, $env:TMPDIR, $env:GOTMPDIR = $oldTemp, $oldTmp, $oldTmpDir, $oldGoTmpDir
    $resolved = (Resolve-Path -LiteralPath $scratch).Path
    if ($resolved -eq $scratch -and $resolved.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) {
        Remove-Item -LiteralPath $resolved -Recurse -Force
    } else {
        throw "Refusing to remove an unexpected benchmark directory."
    }
}
