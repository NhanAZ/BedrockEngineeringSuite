# Bedrock version profiles

See the [release compatibility matrix](release-compatibility.md) for historical
profiles, platform build scope, BDS tests and Golem adapter evidence.

The [profile catalog schema](../internal/bedrockprofile/profile.go) describes exact game versions and their compatible suite runtimes. The [runtime decision](decisions/0027-versioned-suite-runtimes.md) explains why suite builds are installed separately.

## Catalog

The JSON schema identifier is `bedrock-engineering-suite.profiles.v1`. A profile has an ID in the form `<channel>-<game-version>`, an exact game version, release channel, protocol number, runtime ID, feature identifiers and support state. Game versions use three or four numeric components. The protocol number is metadata and is not a user selection. Multiple profiles may reference one runtime after wire compatibility has been verified.

A runtime identifies its protocol and immutable decoder revision. Each platform artifact records the operating system, architecture, file name, byte size, SHA-256 and the names of its signed manifest and signature. Names are relative file names. The manifest must bind the runtime identity, decoder revision, platform and artifact digest before the artifact can be trusted.

The catalog's structural validator checks references and metadata. It does not authenticate artifacts or establish compatibility by itself. The runtime manifest and artifact verification provide the separate trust checks described below.

## Build historical runtimes

The [historical runtime builder](../tools/build-profile-runtime.ps1) builds
stable 1.26.60, 1.26.61, 1.26.62 and 1.26.66 with protocol 2225. It requires
the full Git history, Go and PowerShell. Each build uses the pinned in-tree
codec from the corresponding historical revision. Version 1.26.60 uses the
1.26.61 codec with its game-version constant changed, based on the
[reviewed schema comparison](research/protocol-1.26.60-1.26.61.md).
The script checks the compiled profile and runs a network-settings codec
round-trip before producing the executable.

Use an existing work directory outside the checkout and a new output
directory. The checkout must be clean so the executable records the source
revision. Without a signing key, the output is for local testing only.

```powershell
./tools/build-profile-runtime.ps1 -GameVersion 1.26.62 `
    -WorkDirectory $WorkDirectory -OutputDirectory $NewOutputDirectory
```

For an installable bundle, supply `-SigningKey` with the publisher's
Ed25519 PKCS#8 PEM private key. The builder writes `runtime.json` and
`runtime.json.sig` beside the executable. Keep the key outside the checkout
and configure the matching, independently trusted public key in the host
build. Serve the three files from the same HTTPS directory for installation
through the existing Desktop workflow. No production publisher key or
download endpoint is supplied by the project.

Protocol 2193 (1.26.50/51/52) remains a historical reference. Its older
codec does not expose several fields and packet types used by the current
world analysis. Building it requires additional compatibility work and
validation. The builder rejects these versions.

The historical builds require separate live login, pack and spawn
validation before release. A successful build and codec round-trip do not
establish server compatibility.

## Support and availability

| State | Meaning | Selection |
| --- | --- | --- |
| `supported` | The publisher identifies the profile as supported. | Available when bundled or verified locally. |
| `security-only` | The publisher limits maintenance to security fixes. | Available for explicit selection when installed. |
| `archived` | The profile is retained for historical reference. | Rejected for live selection. |

Bundled, installed and downloadable describe availability. A downloadable profile appears in a verified remote manifest for the current platform. A profile can be supported and still be unavailable locally. Security-only does not trigger automatic updates. Support labels do not prove live compatibility with a particular server.

## Generate a catalog

The [catalog tool](../tools/profile-catalog/main.go) accepts one or more runtime manifests and a separately trusted Ed25519 public key in hexadecimal. Each manifest is signed as exact JSON bytes. Its adjacent `.sig` file contains the base64-encoded signature. The manifest names its platform artifacts, their sizes and hashes, source revision and exact profiles.

```powershell
go run ./tools/profile-catalog -key-hex $TrustedPublisherPublicKey runtime.json
```

The tool verifies the signature, artifact bytes, Go command identity, platform and clean Git revision before emitting a deterministically ordered catalog to standard output. It rejects missing or conflicting metadata. It never executes the artifact. The public key must come from the publisher's established trust policy, independently of the downloaded files. No production publisher key or signed runtime is supplied by this tool.

The signed manifest binds the exact profile and runtime metadata, source revision, platform, artifact name, size and SHA-256. Installation verifies the signature before downloading the selected platform artifact, then checks its bytes and Go build identity. The CLI rechecks the installed artifact and queries the worker's profile identity before launching a command. A publisher key change requires a build configured with the new trusted key. There is no automatic key rotation or trust-on-first-use.

## Resolve a pinned profile

The bundled runtime resolves the current exact game version or its profile ID. An empty selection explicitly means the bundled default. Other values never fall back to it.

The CLI accepts the global option before the command.

```powershell
bedrock-engineering-suite --bedrock-version 1.26.71 version
bedrock-engineering-suite --bedrock-version stable-1.26.71 run --upstream "experience:The Hive"
```

The `version` output includes the selected game version, protocol, profile ID and channel. An unsupported selection exits with code 2 before starting the command or opening a connection. An explicit selection uses the active installed build when available, including when it supplies the bundled profile. The empty selection always uses the bundled build.

For an installed runtime, the resolver selects an exact profile ID or game version, checks platform availability and verifies the installed manifest and executable against the trusted key and catalog. Archived profiles and missing runtimes are rejected. Security-only profiles can be selected explicitly. If a game version identifies multiple channels, use the profile ID. Resolution performs no network requests.

## Install a runtime

The shared installer accepts an explicit profile, an HTTPS manifest URL, a separately trusted publisher key and a local runtime directory. It verifies the signed manifest before downloading only the current platform's artifact. It checks the digest and Go build provenance before publishing the staged directory with a rename. Downloads are bounded and cancellable.

An existing installation is verified and reused when it matches. An invalid or conflicting installation is left untouched. Installation preserves existing active selections. A profile with only one installed build can resolve to that build. Publisher key distribution and the source of downloadable manifests must be configured before a desktop download can be offered. The installer has no built-in publisher key or default remote endpoint.

## Manage installed builds

The shared profile manager keeps verified builds until explicitly removed. Updating installs and verifies the new build before activating it for the requested profile only. Other profiles keep their existing builds. A failed download or verification leaves the active selection unchanged. Rollback selects the previous installed build and makes the former active build available for another rollback.

Removal requires an explicit runtime ID. If any active profile has another installed build, activate its replacement before removing the current build. A build that is the sole source of a profile may be removed explicitly. References to removed builds are cleared. Management operations use an operating-system file lock, which is released on process exit. Damaged installations are reported and are never executed.

## Desktop selection

In **Settings**, select a bundled or installed profile. To discover a downloadable runtime, enter its HTTPS manifest URL and choose **Check signed manifest**. The check verifies the publisher signature and displays the available profiles without downloading the executable. **Verify and install** downloads the selected platform build. Select the installed profile explicitly afterward.

When a signed manifest supplies a newer build for an installed profile, **Verify and update** activates that build for the selected profile after verification. The installed runtime list shows active and previous builds. Use **Activate** to select another installed build, **Roll back** to return to the previous build, or **Remove runtime** and confirm to delete a build. An error leaves the active selection unchanged. A build still used by a profile with an alternative must be switched before removal.

Builds without a configured publisher key can use the bundled profile only. Supply the independently established Ed25519 public key to both CLI and desktop builds with `-ProfilePublisherKey` or the `BES_PROFILE_PUBLISHER_KEY` environment variable. The Windows, Linux and macOS desktop build scripts accept this setting. The key is public and must be obtained through the publisher's trusted release process. The build scripts do not generate a publisher key.

The CLI verifies an installed runtime and checks its local version output before launching it for the command. The worker must identify the exact profile, channel and protocol. An unavailable or damaged installation is reported before a session starts. The desktop stores the selected profile ID locally and will not silently replace a missing selection.

Live proxy and Golem captures record the selected profile and available runtime and decoder identities in the manifest and session start event. See the [capture format](capture-format.md#manifest) for the distinction between configured and negotiated versions and for older captures.
