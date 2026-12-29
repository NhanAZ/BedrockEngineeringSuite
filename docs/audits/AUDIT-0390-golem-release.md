# AUDIT-0390 - Golem release packaging

- Commit subject: `build(release): package the Golem server adapter`

The Windows release build now prepares two PHARs, a source ZIP and a checksum
list. The source ZIP includes the locked patched runtime, companion source,
build scripts, GPL and MIT notices, and a per-file provenance manifest.
The build verifies the source archive and rebuilds both PHARs from it.
Publishing remains part of an explicitly requested suite release.

The previous upstream PHAR builder included a platform-dependent CLI exclusion
on Windows. The suite builder packages only the 46 locked runtime entries.
The builders normalize source line endings and PHAR manifest timestamps and
permissions. The [PHP PHAR format](https://www.php.net/manual/en/phar.fileformat.phar.php)
and [file entry format](https://www.php.net/manual/en/phar.fileformat.manifestfile.php)
describe the manifest fields. SHA-256 PHAR signatures provide integrity.

Two independent source ZIP builds matched. Rebuilding the PHARs from the ZIP
matched the release build byte for byte. Both PHARs were then exercised against
the pinned server revisions in [AUDIT-0389](AUDIT-0389-golem-pmmp-conformance.md).
Each server passed 74 action checks and 25 behaviour checks.

| Artifact | SHA-256 |
| --- | --- |
| Golem.phar | `85703e1393e2519bec406bd863826b7a8126b9bf9d63080ced4470f426ac5e8b` |
| GolemAgent.phar | `2e52a31b3bce7747307ddafc9fe644f4f28e10e41496229fdb6c4bbc0a53f678` |
| GolemAgent-source.zip | `90e988a451007b3b0f9d13b74e5c7434fb74ad5ec6983c3ebefc4f30d2b9d7b5` |

The quality gate also rebuilds the companion and compares its hashes. The
recorded hashes identify the local build. Future releases must generate and
verify their own checksums. No release or upload was performed.
