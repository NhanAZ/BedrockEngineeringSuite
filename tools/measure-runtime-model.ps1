param(
    [Parameter(Mandatory)]
    [string]$WorkDirectory,
    [ValidateRange(1, 100)]
    [int]$Iterations = 10
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$work = Join-Path (Resolve-Path $WorkDirectory).Path ("runtime-model-" + [guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $work
$originalWorkspace = $env:GOWORK
$env:GOWORK = 'off'

function Invoke-PocGo {
    param([string[]]$Arguments)
    & go @Arguments
    if ($LASTEXITCODE -ne 0) { throw "go $($Arguments -join ' ') failed with $LASTEXITCODE" }
}

function Write-PocFile {
    param([string]$Name, [string]$Content)
    $path = Join-Path $work $Name
    $null = New-Item -ItemType Directory -Force -Path (Split-Path $path)
    [System.IO.File]::WriteAllText($path, $Content, [System.Text.UTF8Encoding]::new($false))
}

try {
    Push-Location $work
    $download = (Invoke-PocGo @('mod', 'download', '-json', 'github.com/sandertv/gophertunnel@v1.62.0') | Out-String) | ConvertFrom-Json
    if ($download.Origin.Hash -ne '7a556a07335b663744b50d38062636ad8283f314') {
        throw 'Unexpected legacy source revision'
    }
    Copy-Item -LiteralPath $download.Dir -Destination (Join-Path $work 'legacy-source') -Recurse
    $legacy = Join-Path $work 'legacy-source'
    foreach ($file in Get-ChildItem $legacy -Recurse -File -Filter '*.go') {
        $content = [System.IO.File]::ReadAllText($file.FullName)
        if ($content.Contains('github.com/sandertv/gophertunnel')) {
            $file.IsReadOnly = $false
            [System.IO.File]::WriteAllText($file.FullName, $content.Replace('github.com/sandertv/gophertunnel', 'example.com/bes-legacy'), [System.Text.UTF8Encoding]::new($false))
        }
    }
    $legacyMod = Join-Path $legacy 'go.mod'
    (Get-Item $legacyMod).IsReadOnly = $false
    $content = [System.IO.File]::ReadAllText($legacyMod).Replace('github.com/sandertv/gophertunnel', 'example.com/bes-legacy')
    [System.IO.File]::WriteAllText($legacyMod, $content, [System.Text.UTF8Encoding]::new($false))
    Copy-Item (Join-Path $root 'go.mod'), (Join-Path $root 'go.sum') -Destination $work
    Invoke-PocGo @('mod', 'edit', '-module=example.com/bes-runtime-poc',
        "-replace=github.com/sandertv/gophertunnel=$($root.Replace('\', '/'))/third_party/gophertunnel",
        "-replace=github.com/sandertv/go-raknet=$($root.Replace('\', '/'))/third_party/go-raknet",
        '-require=example.com/bes-legacy@v0.0.0',
        "-replace=example.com/bes-legacy=$($legacy.Replace('\', '/'))")

    Write-PocFile 'contract/contract.go' @'
package contract

type Result struct {
    Profile, Role, Version, Wire string
    Protocol, PacketID, Decoded int32
}

func ValidRole(role string) bool {
    switch role {
    case "cli", "proxy", "golem", "mcp", "api":
        return true
    }
    return false
}
'@
    $codec = @'
package CODECPACKAGE

import (
    "bytes"
    "encoding/hex"
    "example.com/bes-runtime-poc/contract"
    "CODECPATH/minecraft/protocol"
    "CODECPATH/minecraft/protocol/packet"
)

func Run(role string) contract.Result {
    original := packet.RequestNetworkSettings{ClientProtocol: protocol.CurrentProtocol}
    var buf bytes.Buffer
    original.Marshal(protocol.NewWriter(&buf, 0))
    wire := hex.EncodeToString(buf.Bytes())
    var decoded packet.RequestNetworkSettings
    decoded.Marshal(protocol.NewReader(&buf, 0, true))
    return contract.Result{
        Profile: "PROFILE", Role: role, Version: protocol.CurrentVersion,
        Protocol: protocol.CurrentProtocol, PacketID: int32(original.ID()),
        Wire: wire, Decoded: decoded.ClientProtocol,
    }
}
'@
    Write-PocFile 'modern/codec.go' $codec.Replace('CODECPACKAGE', 'modern').Replace('CODECPATH', 'github.com/sandertv/gophertunnel').Replace('PROFILE', 'current')
    Write-PocFile 'legacy/codec.go' $codec.Replace('CODECPACKAGE', 'legacy').Replace('CODECPATH', 'example.com/bes-legacy').Replace('PROFILE', 'legacy')
    $worker = @'
package main
import (
    "encoding/json"
    "os"
    "example.com/bes-runtime-poc/contract"
    "example.com/bes-runtime-poc/CODECPACKAGE"
)
func main() {
    if len(os.Args) != 2 || !contract.ValidRole(os.Args[1]) { os.Exit(2) }
    if err := json.NewEncoder(os.Stdout).Encode(CODECPACKAGE.Run(os.Args[1])); err != nil { os.Exit(1) }
}
'@
    Write-PocFile 'cmd/current/main.go' $worker.Replace('CODECPACKAGE', 'modern')
    Write-PocFile 'cmd/legacy/main.go' $worker.Replace('CODECPACKAGE', 'legacy')
    Write-PocFile 'cmd/embedded/main.go' @'
package main
import (
    "encoding/json"
    "os"
    "example.com/bes-runtime-poc/contract"
    "example.com/bes-runtime-poc/modern"
    "example.com/bes-runtime-poc/legacy"
)
func main() {
    if len(os.Args) != 3 || !contract.ValidRole(os.Args[2]) { os.Exit(2) }
    var result contract.Result
    switch os.Args[1] {
    case "current": result = modern.Run(os.Args[2])
    case "legacy": result = legacy.Run(os.Args[2])
    default: os.Exit(2)
    }
    if err := json.NewEncoder(os.Stdout).Encode(result); err != nil { os.Exit(1) }
}
'@
    Write-PocFile 'cmd/external/main.go' @'
package main
import (
    "crypto/ed25519"
    "crypto/rand"
    "crypto/sha256"
    "fmt"
    "os"
    "os/exec"
    "path/filepath"
    "example.com/bes-runtime-poc/contract"
)
func fail(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
func digest(path string) ([]byte, error) {
    b, err := os.ReadFile(path)
    if err != nil { return nil, err }
    h := sha256.Sum256(b)
    return h[:], nil
}
func main() {
    if len(os.Args) < 3 { os.Exit(2) }
    dir := os.Args[2]
    if os.Args[1] == "sign" {
        pub, priv, err := ed25519.GenerateKey(rand.Reader)
        if err != nil { fail(err) }
        if err := os.WriteFile(filepath.Join(dir, "public.key"), pub, 0600); err != nil { fail(err) }
        for _, profile := range []string{"current", "legacy"} {
            h, err := digest(filepath.Join(dir, profile + ".exe"))
            if err != nil { fail(err) }
            if err := os.WriteFile(filepath.Join(dir, profile + ".sig"), ed25519.Sign(priv, h), 0600); err != nil { fail(err) }
        }
        return
    }
    if os.Args[1] == "run" {
        if len(os.Args) != 5 || !contract.ValidRole(os.Args[4]) { os.Exit(2) }
    } else if os.Args[1] != "verify" || len(os.Args) != 4 { os.Exit(2) }
    profile := os.Args[3]
    if profile != "current" && profile != "legacy" { os.Exit(2) }
    path := filepath.Join(dir, profile + ".exe")
    pub, err := os.ReadFile(filepath.Join(dir, "public.key")); if err != nil { fail(err) }
    sig, err := os.ReadFile(filepath.Join(dir, profile + ".sig")); if err != nil { fail(err) }
    h, err := digest(path); if err != nil { fail(err) }
    if len(pub) != ed25519.PublicKeySize || !ed25519.Verify(pub, h, sig) { fail(fmt.Errorf("signature rejected")) }
    if os.Args[1] == "verify" { return }
    cmd := exec.Command(path, os.Args[4])
    cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
    if err := cmd.Run(); err != nil { fail(err) }
}
'@
    foreach ($name in 'embedded', 'external', 'current', 'legacy') {
        Invoke-PocGo @('build', '-mod=mod', '-trimpath', '-o', (Join-Path $work "$name.exe"), "./cmd/$name")
    }
    & (Join-Path $work 'external.exe') sign $work
    if ($LASTEXITCODE) { throw 'Signing failed' }
    $embedded = Join-Path $work 'embedded.exe'
    $external = Join-Path $work 'external.exe'
    foreach ($profile in 'current', 'legacy', 'current') {
        foreach ($role in 'cli', 'proxy', 'golem', 'mcp', 'api') {
            $a = & $embedded $profile $role
            if ($LASTEXITCODE) { throw 'Embedded codec failed' }
            $b = & $external run $work $profile $role
            if ($LASTEXITCODE -or $a -ne $b) { throw "Codec mismatch for $profile/$role" }
            $result = $a | ConvertFrom-Json
            if ($result.Decoded -ne $result.Protocol) { throw 'Round-trip failed' }
        }
    }
    $tampered = Join-Path $work 'tampered'
    $null = New-Item -ItemType Directory -Path $tampered
    foreach ($name in 'current.exe', 'current.sig', 'public.key') {
        Copy-Item (Join-Path $work $name) $tampered
    }
    $tamperPath = Join-Path $tampered 'current.exe'
    $stream = [System.IO.File]::Open($tamperPath, 'Append')
    try { $stream.WriteByte(0) } finally { $stream.Dispose() }
    $null = & $external run $tampered current cli 2>$null
    if ($LASTEXITCODE -eq 0) { throw 'Tampered worker accepted' }
    $install = Join-Path $work 'installed'
    $null = New-Item -ItemType Directory -Path $install
    foreach ($profile in 'legacy', 'current') {
        $stage = Join-Path $install ("stage-" + $profile)
        $null = New-Item -ItemType Directory -Path $stage
        foreach ($name in "$profile.exe", "$profile.sig", 'public.key') {
            Copy-Item (Join-Path $work $name) $stage
        }
        & $external verify $stage $profile
        if ($LASTEXITCODE) { throw 'Staged installation failed verification' }
        Move-Item -LiteralPath $stage -Destination (Join-Path $install $profile)
    }
    $null = & $external verify $tampered current 2>$null
    if ($LASTEXITCODE -eq 0) { throw 'Invalid update accepted' }
    foreach ($profile in 'current', 'legacy') {
        $installed = Join-Path $install $profile
        $actual = & $external run $installed $profile cli
        if ($LASTEXITCODE) { throw 'Installed profile unavailable after update' }
        $expected = & $embedded $profile cli
        if ($LASTEXITCODE -or $actual -ne $expected) { throw 'Rollback mismatch' }
    }
    $measurements = foreach ($model in 'embedded', 'external') {
        foreach ($profile in 'current', 'legacy') {
            $watch = [System.Diagnostics.Stopwatch]::StartNew()
            for ($i = 0; $i -lt $Iterations; $i++) {
                if ($model -eq 'embedded') { $null = & $embedded $profile cli }
                else { $null = & $external run $work $profile cli }
                if ($LASTEXITCODE) { throw 'Benchmark failed' }
            }
            $watch.Stop()
            [pscustomobject]@{ Model = $model; Profile = $profile; Iterations = $Iterations; MeanMs = $watch.Elapsed.TotalMilliseconds / $Iterations }
        }
    }
    $sizes = Get-ChildItem $work -File -Filter '*.exe' | Select-Object Name, Length
    Compress-Archive -LiteralPath (Join-Path $work 'embedded.exe') -DestinationPath (Join-Path $work 'embedded.zip')
    Compress-Archive -LiteralPath @('external.exe','current.exe','legacy.exe','current.sig','legacy.sig','public.key' | ForEach-Object { Join-Path $work $_ }) -DestinationPath (Join-Path $work 'external.zip')
    $report = [pscustomobject]@{
        WorkDirectory = $work
        LegacyRevision = $download.Origin.Hash
        Sizes = $sizes
        ZipSizes = @(Get-ChildItem $work -File -Filter '*.zip' | Select-Object Name, Length)
        Startup = $measurements
        Checks = 'round-trip, role parity, signed worker, tamper rejection, staged install, rollback'
    }
    $report | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $work 'report.json')
    $report | ConvertTo-Json -Depth 5
} finally {
    Pop-Location
    $env:GOWORK = $originalWorkspace
}
