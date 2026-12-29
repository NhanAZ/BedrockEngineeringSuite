# BDS version source verification, 2026-12-29

## Sources and scope

The [Bedrock-OSS catalog](https://github.com/Bedrock-OSS/BDS-Versions/tree/59184b5a5ea79c928bad9b5741ecfba9844bfac6)
was inspected at commit `59184b5a5ea79c928bad9b5741ecfba9844bfac6`.
The [version index](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/versions.json)
lists stable and preview histories separately for Linux and Windows.
The per-build JSON records contain a version, platform, build ID, date,
SHA-1, size and download URL. Their `commit_hash` is a build metadata
field and differs from the catalog revision.

The [official download page](https://www.minecraft.net/en-us/download/server/bedrock)
offers Windows and Ubuntu Linux builds. The [official links response](https://net-secondary.web.minecraft-services.net/api/v1.0/download/links)
provided the four current URLs below at the time of review. It did not
provide a historical catalog or a SHA-256 for these downloads.
The official [setup guidance](https://help.minecraft.net/hc/en-us/articles/49914677714957)
distinguishes stable and preview clients and identifies supported platforms.

## Observations

The following records agreed with the official current links. HTTP HEAD
returned 200 and the listed content length for each URL. The sizes and SHA-1
values came from the linked community records. No archive body was downloaded
or hashed in this research pass.

| Platform | Channel | Version | Bytes | Catalog SHA-1 | Record |
| --- | --- | --- | ---: | --- | --- |
| Linux | stable | 1.26.71.1 | 102077898 | `12f24a06d0ffb0e6d21fe1758bfb056821e9fdf3` | [Linux](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/linux/1.26.71.1.json) |
| Windows | stable | 1.26.71.1 | 92979311 | `a26ed5d8e15afbcce6cd15fff47062886f10f283` | [Windows](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/windows/1.26.71.1.json) |
| Linux | preview | 1.27.0.22 | 101967456 | `b2ebb09993ac9e0750f56e7677473f3d67aea344` | [Linux preview](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/linux_preview/1.27.0.22.json) |
| Windows | preview | 1.27.0.22 | 106034793 | `bcc2febbce535913e85c4dc7aa5bdc44cfd04680` | [Windows preview](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/windows_preview/1.27.0.22.json) |

HEAD also returned 200 with matching lengths for the sampled historical
[Linux 1.21.0.03](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/linux/1.21.0.03.json),
[Linux 1.6.0.15](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/linux/1.6.0.15.json)
and [Windows 1.6.0.15](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/windows/1.6.0.15.json)
URLs. This is a reachability sample, and historical availability can change.
Preview history was observed in the index without testing every artifact.

## Provenance and decision

The pinned [workflow](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/.github/workflows/fetch.yml)
has a ten-minute schedule and supplies manifest URLs through secrets.
The [fetch script](https://github.com/Bedrock-OSS/BDS-Versions/blob/59184b5a5ea79c928bad9b5741ecfba9844bfac6/fetch.sh)
writes the manifests and rebuilds version lists from record filenames.
The upstream manifest endpoints cannot be verified from the public workflow
secrets. SHA-1 is therefore community-reported metadata, with no independent
official checksum established by this review. A downloaded artifact must be
checked against any available source checksum and receive a locally computed
SHA-256 with its provenance.

The repository API reported no detected license and the pinned tree had no
license or notice file. A grant to reuse the catalog data was not established.
Use it for discovery pending a reuse decision, and obtain current URLs from
the official response where possible. Do not vendor the catalog or server
archives. The [Minecraft EULA](https://www.minecraft.net/en-us/eula) applies
to the official software. Record the exact source revision and distinguish
community-reported historical metadata from official current links.
