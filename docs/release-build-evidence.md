# Release build evidence

The [v0.10.0 release validation bundle](https://github.com/NhanAZ/BedrockEngineeringSuite/releases/download/v0.10.0/validation.json)
contains the six original reports below. Each reports suite version `0.10.0`
and tested revision `e821aabee1878800f4f1a55611d5394b19d8ef64`.
The [tagged protocol constants](https://github.com/NhanAZ/BedrockEngineeringSuite/blob/e821aabee1878800f4f1a55611d5394b19d8ef64/third_party/gophertunnel/minecraft/protocol/info.go)
identify the bundled client as 1.26.71 / 2259. Each report records the same
upstream protocol and game version. The later profile name
`stable-1.26.71` describes that client, but the historical reports do not
record a profile ID, runtime ID or exact server software build.

| Report in the bundle | Server | Exact server build |
| --- | --- | --- |
| `the-hive.json` | The Hive | Not observed |
| `galaxite.json` | Galaxite | Not observed |
| `lifeboat.json` | Lifeboat | Not observed |
| `mineville-zeqa.json` | Mineville Zeqa | Not observed |
| `enchanted.json` | Enchanted | Not observed |
| `cubecraft.json` | CubeCraft | Not observed |

The negotiated protocol is not a server software build identifier. The public
reports do not establish which server build served each connection. Preserve
these reports unchanged. Exact server builds remain unknown unless an
independent, session-specific source establishes them.

For new captures, the [report generator](../tools/create-validation-report.ps1)
copies the recorded profile, runtime ID and decoder revision into
`bedrock_profile`. The suite version and tested Git revision remain in
`binary_version` and `tested_revision`. Missing historical profile metadata
is represented as null. The `server_build` record defaults to
`not_observed`. When an independently verified source identifies the exact
server build for the session, supply `-ServerBuild` and
`-ServerBuildEvidence` to the generator. The latter must be a public HTTPS
URL without credentials, query or fragment. The generator checks the format
of these inputs. The operator is responsible for verifying the source and its
connection to the session. Do not use a game version, protocol number or
current server announcement as proof of a historical build.

The release gate checks the profile against the configured game version and
protocol when the new identity fields are present. It requires a runtime ID
and an immutable decoder revision, and validates the server-build record's
shape. A `not_observed` record must have empty build and evidence fields.
`operator_verified` requires a build ID and an HTTPS evidence URL without
credentials, query or fragment. Historical reports without both identity
fields remain readable under the existing gate.

The [Mojang NetherNet onboarding guide](https://github.com/Mojang/bedrock-protocol-docs/blob/dce46076462ac277d023710900563406987e77d2/additional_docs/NetherNetOnboardingGuide.md)
lists the fields returned by `GET /v1/join` and distinguishes the protocol
and game version from server metadata. Its documented response contains no
exact server software build. This does not rule out other operator evidence.
The gate checks the record format and consistency, and cannot independently
verify the operator's claim or associate a public announcement with a session.
The six historical server builds remain unobserved.
