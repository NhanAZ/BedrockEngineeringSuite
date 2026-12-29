# BDS test instances

Bedrock Dedicated Server builds are separate from suite client protocol
profiles. A BDS version does not imply a compatible client profile. Record
both when testing a connection.

See the [BDS test compatibility matrix](bds-test-compatibility.md) for observed
flows, platform coverage and download availability.

## Local build catalog

`internal/bds` reads the versioned local catalog with `ReadCatalog` and
selects an exact version, channel and platform with `Select`. Version spelling
is preserved, including leading zeros. The schema is
`bedrock-engineering-suite.bds-catalog.v1`. A catalog contains a nonempty
`builds` array. Each build contains `version`, `channel` (`stable` or
`preview`), `platform` (`linux` or `windows`), `download_url`,
`source`, and `expected_size` in bytes. Optional `source_sha1` and
`source_sha256` contain lowercase hexadecimal archive checksums supplied by
the metadata source.

The source has `kind`, `url` and `revision`. For `official_links`, use
the official links endpoint and the lowercase SHA-256 of its exact response
bytes. The current endpoint does not provide archive checksums. Obtain the
expected size from the official download response. For `community_catalog`,
use a pinned raw Bedrock-OSS record URL and its 40-character Git commit.
The record's checksum and size remain community-reported. Review provenance
and reuse rights before importing any metadata. See the
[source review](research/bds-version-sources-2026-12-29.md).

Validation rejects mismatched official download paths, duplicate selections,
unknown fields, duplicate JSON keys, invalid checksums and excessive sizes.
The catalog is limited to 1 MiB and each archive to 1 GiB. Structural
validation does not fetch or authenticate source metadata. Verify the source
response and revision independently before using a local catalog. Downloaded
archives require their own integrity checks and a locally computed SHA-256.
Keep catalogs and downloaded builds outside the source repository.

## Installation

`bds.Install` downloads only the selected official URL into a fresh staging
directory. It checks the expected size, available source checksums and a
locally computed SHA-256. Range responses must match the requested bytes.
Multiple ranges require a stable strong ETag or a source checksum. Redirects
are rejected. The archive, extracted server and receipt are published
together after validation. Existing installations are never replaced.

Extraction rejects traversal, links, conflicting names, reserved Windows
names and excessive archive sizes or entry counts. A platform executable
must be present at the archive root. The installer does not execute it.
The optional `TestInstallOfficialBuild` reads an independently verified
local catalog from `BES_BDS_TEST_CATALOG` and downloads its first build into
a test temporary directory. Normal tests use synthetic archives.

## Isolated instances

`bds.CreateInstance` verifies the installed archive against its receipt,
extracts it into a new instance directory and creates a separate world and
logs directory. It preserves the distribution's other settings while setting
the instance name, world name and two server ports in `server.properties`.
Existing instance directories are never overwritten. Ports are checked while
creating the instance and released after publication. Availability must be
checked again before starting the server. The primary port is checked for
both UDP and TCP signaling.

The instance record contains the exact BDS build and archive SHA-256.
The client profile is selected separately. Set `BES_BDS_TEST_INSTANCE=1`
with the optional official installation test to exercise instance creation.
Instance roots must be dedicated managed directories outside user worlds.

## Process lifecycle

`bds.Start` checks the instance record, platform, configuration and UDP
ports before starting the server. It waits up to 30 seconds for the server's
startup message. The returned process must be stopped with `Stop`, which
requests a graceful shutdown and terminates the owned process after a
10-second grace period. Cancellation stops waiting while shutdown continues.
Lifecycle errors carry a code for callers. `LogTail` reads a bounded local
log tail of at most 1 MiB.

The BDS process may listen on wildcard network addresses. Separate instance
directories and ports do not provide network isolation. Use the host firewall
when network access must be restricted. A stale `.running.lock` after a
suite crash requires checking that the owned server has stopped before
removing the lock manually.

## Golem network integration test

The opt-in `TestBDSNetwork` downloads the first build from
`BES_BDS_TEST_CATALOG` and runs two fresh instances on the local host. Set
`BES_BDS_NETWORK_TEST=1` to enable it. The selected stable build must match the
bundled client game version and host platform. The test uses the suite's
authorized default cached account with interactive sign-in disabled. It
requires access to the Minecraft authentication services.

Run `go test ./internal/golemnet -run '^TestBDSNetwork$' -count=1 -v -timeout 6m`.
The test connects through local NetherNet signaling, checks login, pack
negotiation and spawn, and closes the client and server. One scenario has no
custom pack and the other serves a synthetic pack with a fixed identity.
It checks the received pack identity and the observed transfer packets.
Normal tests do not download or start BDS.

The tested BDS build listens for NetherNet signaling on TCP at the configured
server port and negotiates its data transport separately. The lifecycle
checks both TCP signaling and UDP availability before launch. These probes
cannot guarantee the ports remain free until the server binds them. BDS may also listen on wildcard
addresses. Restrict access with the host firewall where necessary.

## Desktop management

Open **BDS instances** in the desktop workspace and select an existing trusted
management root containing `builds` and `instances`. Install builds through
the existing BDS installation workflow before selecting one in the desktop.
Enter a new instance name to create an isolated copy, then use Start, Stop and
View log. Refresh updates the instance list. The log view shows at most 64 KiB.

The desktop uses the shared BDS manager and stops only processes it started
when the application closes. Stop those instances before switching roots.
The selected root is remembered locally. Selecting a root grants authority to
execute its server binaries. Logs may contain private server information.
