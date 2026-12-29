# Bedrock version profiles

The [profile catalog schema](../internal/bedrockprofile/profile.go) describes exact game versions and their compatible suite runtimes. The [runtime decision](decisions/0027-versioned-suite-runtimes.md) explains why suite builds are installed separately.

## Catalog

The JSON schema identifier is `bedrock-engineering-suite.profiles.v1`. A profile has an ID in the form `<channel>-<game-version>`, an exact game version, release channel, protocol number, runtime ID, feature identifiers and support state. Game versions use three or four numeric components. The protocol number is metadata and is not a user selection. Multiple profiles may reference one runtime after wire compatibility has been verified.

A runtime identifies its protocol and immutable decoder revision. Each platform artifact records the operating system, architecture, file name, byte size, SHA-256 and the names of its signed manifest and signature. Names are relative file names. The manifest must bind the runtime identity, decoder revision, platform and artifact digest before the artifact can be trusted.

The support states are `supported`, `security-only` and `archived`. Installation is local state and is independent of the support state. The catalog's structural validator checks references and metadata. It does not authenticate artifacts or establish compatibility by itself.

No downloadable catalog or profile selector is enabled by this schema alone. Catalog generation, selection and installation are tracked in the [roadmap](roadmap.md).

## Generate a catalog

The [catalog tool](../tools/profile-catalog/main.go) accepts one or more runtime manifests and a separately trusted Ed25519 public key in hexadecimal. Each manifest is signed as exact JSON bytes. Its adjacent `.sig` file contains the base64-encoded signature. The manifest names its platform artifacts, their sizes and hashes, source revision and exact profiles.

```powershell
go run ./tools/profile-catalog -key-hex $TrustedPublisherPublicKey runtime.json
```

The tool verifies the signature, artifact bytes, Go command identity, platform and clean Git revision before emitting a deterministically ordered catalog to standard output. It rejects missing or conflicting metadata. It never executes the artifact. The public key must come from the publisher's established trust policy, independently of the downloaded files. No production publisher key or signed runtime is supplied by this tool.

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

An existing installation is verified and reused when it matches. An invalid or conflicting installation is left untouched. Installation does not change the active profile. Publisher key distribution and the source of downloadable manifests must be configured before a desktop download can be offered. The installer has no built-in publisher key or default remote endpoint.

## Manage installed builds

The shared profile manager keeps verified builds until explicitly removed. Updating installs and verifies the new build before activating it for the requested profile only. Other profiles keep their existing builds. A failed download or verification leaves the active selection unchanged. Rollback selects the previous installed build and makes the former active build available for another rollback.

Removal requires an explicit runtime ID. If any active profile has another installed build, activate its replacement before removing the current build. A build that is the sole source of a profile may be removed explicitly. References to removed builds are cleared. Management operations use an operating-system file lock, which is released on process exit. Damaged installations are reported and are never executed.

## Desktop selection

In **Settings**, select a bundled or installed profile. To discover a downloadable runtime, enter its HTTPS manifest URL and choose **Check signed manifest**. The check verifies the publisher signature and displays the available profiles without downloading the executable. **Verify and install** downloads the selected platform build. Select the installed profile explicitly afterward.

When a signed manifest supplies a newer build for an installed profile, **Verify and update** activates that build for the selected profile after verification. The installed runtime list shows active and previous builds. Use **Activate** to select another installed build, **Roll back** to return to the previous build, or **Remove runtime** and confirm to delete a build. An error leaves the active selection unchanged. A build still used by a profile with an alternative must be switched before removal.

Builds without a configured publisher key can use the bundled profile only. Supply the independently established Ed25519 public key to both CLI and desktop builds with `-ProfilePublisherKey` or the `BES_PROFILE_PUBLISHER_KEY` environment variable. The key is public and must be obtained through the publisher's trusted release process. The build scripts do not generate a publisher key.

The CLI verifies an installed runtime and checks its local version output before launching it for the command. The worker must identify the exact profile, channel and protocol. An unavailable or damaged installation is reported before a session starts. The desktop stores the selected profile ID locally and will not silently replace a missing selection.

Live proxy and Golem captures record the selected profile and available runtime and decoder identities in the manifest and session start event. See the [capture format](capture-format.md#manifest) for the distinction between configured and negotiated versions and for older captures.
