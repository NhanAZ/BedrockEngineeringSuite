# Bedrock version runtime experiment

Reviewed 2026-12-29 for P0-C02. The [decision](../decisions/0027-versioned-suite-runtimes.md) selects separately installed, signed suite runtimes. The [measurement script](../../tools/measure-runtime-model.ps1) builds a disposable codec experiment and checks both approaches.

## Sources and method

The current codec is the suite's patched [gophertunnel source](../../third_party/gophertunnel/BEDROCKENGINEERINGSUITE_PATCH.md) at suite revision `8e74a90d3aae22b925125a0fc83d39f7c5301966`. Its [constants](../../third_party/gophertunnel/minecraft/protocol/info.go) select 1.26.71 and 2259. The older candidate uses upstream gophertunnel [v1.62.0](https://github.com/Sandertv/gophertunnel/tree/7a556a07335b663744b50d38062636ad8283f314), revision `7a556a07335b663744b50d38062636ad8283f314`, with [1.26.50 and 2193](https://github.com/Sandertv/gophertunnel/blob/7a556a07335b663744b50d38062636ad8283f314/minecraft/protocol/info.go). The [Mojang release](https://github.com/Mojang/bedrock-protocol-docs/releases/tag/v1.26.50) confirms that mapping. Upstream is [MIT licensed](https://github.com/Sandertv/gophertunnel/blob/7a556a07335b663744b50d38062636ad8283f314/LICENSE).

Go's [module selection](https://go.dev/doc/modules/gomod-ref) chooses one version of a module path in a build list. The experiment copies the older module into the temporary workspace and rewrites its import path to compile both codecs in one binary. Separate workers each contain one codec. No copied upstream source is committed by the experiment.

Run from a Windows checkout with Go, PowerShell and network access. Supply an existing temporary directory outside the source tree.

```powershell
./tools/measure-runtime-model.ps1 -WorkDirectory C:/path/to/temporary-directory -Iterations 10
```

The script writes a new uniquely named directory with generated source, binaries, archives and a report. It verifies the legacy module revision and uses Go module checksums. The probe round-trips a real `RequestNetworkSettings` packet through each codec. The same result is checked for the simulated CLI, proxy, Golem, MCP and API roles. It signs worker digests with an ephemeral Ed25519 test key, rejects a modified worker, stages verified installations and selects the prior profile again. The test public key is supplied alongside the artifacts for the experiment.

## Results

Windows 11 amd64, Go 1.27.5, 10 process launches per measurement. Times include PowerShell process invocation, and the external case includes signature verification and a worker launch. Results are indicative of this small probe and this machine.

| Measurement | Embedded | Separate workers |
| --- | --- | --- |
| Executable bytes | 5,711,872 | Host 3,398,144, current 5,321,216, legacy 5,270,016 |
| ZIP bytes | 3,124,858 | 7,985,162 including host, workers and test signatures |
| Mean current startup and round-trip | 32.44 ms | 74.37 ms |
| Mean legacy startup and round-trip | 27.63 ms | 63.07 ms |
| Update and rollback | Rebuild the combined binary to change a codec | Verified staged directories preserve both versions; an invalid worker is rejected and the earlier version remains selectable |

The ZIPs contain the probe executables. The [desktop build](../../tools/build-desktop.ps1) currently bundles the Windows GUI and CLI tools. A full suite runtime and GUI were not built for each profile in this experiment. The separate model adds artifact distribution, verification and storage costs. Desktop packaging should bundle a default runtime and allow explicitly selected additional runtimes to be installed.

## Trade-offs and limits

Embedding offers direct Go calls and lower startup cost. Multiple upstream versions require distinct package paths or maintained adapters, and changing one codec changes the combined release. Separate suite executables keep protocol-specific dependencies and patches isolated, and permit independent installation and rollback. They introduce process lifecycle, IPC, signing and compatibility work. Launch one runtime for a session or command rather than for each packet.

The prototype checks codec output and profile selection through role labels. It does not exercise the actual CLI, proxy, Golem, MCP or public SDK integration, network login or world spawn. The staged-directory test does not prove atomic activation under crashes. Its adjacent test public key provides no production trust anchor. A production design needs a pinned publisher key, signed metadata binding version and platform to the artifact digest, key rotation, bounded downloads and crash-safe installation. It must avoid executing an unverified artifact and retain the previous working installation on failure. P1-A and P2-E cover the actual profile and interface contracts.
