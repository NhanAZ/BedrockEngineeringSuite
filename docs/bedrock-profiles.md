# Bedrock version profiles

The [profile catalog schema](../internal/bedrockprofile/profile.go) describes exact game versions and their compatible suite runtimes. The [runtime decision](decisions/0027-versioned-suite-runtimes.md) explains why suite builds are installed separately.

## Catalog

The JSON schema identifier is `bedrock-engineering-suite.profiles.v1`. A profile has a stable ID, exact game version, release channel, protocol number, runtime ID, feature identifiers and support state. Game versions use three or four numeric components. The protocol number is metadata and is not a user selection. Multiple profiles may reference one runtime after wire compatibility has been verified.

A runtime identifies its protocol and immutable decoder revision. Each platform artifact records the operating system, architecture, file name, byte size, SHA-256 and the names of its signed manifest and signature. Names are relative file names. The manifest must bind the runtime identity, decoder revision, platform and artifact digest before the artifact can be trusted.

The support states are `supported`, `security-only` and `archived`. Installation is local state and is independent of the support state. The catalog's structural validator checks references and metadata. It does not authenticate artifacts or establish compatibility by itself.

No downloadable catalog or profile selector is enabled by this schema alone. Catalog generation, selection and installation are tracked in the [roadmap](roadmap.md).
