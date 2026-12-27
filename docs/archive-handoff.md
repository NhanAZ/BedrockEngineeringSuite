# Resource-pack snapshot handoff

Use this procedure for an authorized collection or after verifying a
published release. The [archive utility](../cmd/bedrock-pack-archive/README.md)
produces local files. A release or a successful import grants no rights
to redistribute them. Keep operator inputs, storage locations, raw reports,
keys and mappings private. Never put them in a public issue or build log.
The pack destination is [NhanAZ-Assets](https://github.com/NhanAZ-Assets).
Raw capture archives and pack snapshots have separate destinations and policies.
The designated asset repositories are private. Verify each repository's
visibility and owner before upload. Once the maintainer approves the targets
and private destination, that approval covers the stated handoff without
repeated confirmation. Private visibility does not itself grant content rights.

## 1. Establish scope

Record the approved targets, expected routes, source roots, capture policy,
destination and retention requirements privately. Record the build revision,
protocol and collection time in UTC. For a release, distinguish the published
candidate from the runtime revision in the validation reports.

Inspect **every supplied root** before changing anything. Include older
batches and nested outputs. Classify closed captures, indexed extractions,
legacy unindexed folders, unrelated files and unreadable inputs separately.
Record counts and unresolved items. Preserve original paths and bytes.
Do not guess the purpose of unknown files or derive a destination from a
folder name. If required inputs or authorization are missing, record a
pending handoff and keep the evidence.

## 2. Reconcile evidence

1. Verify each capture and import into an isolated output directory.
   Use [collection routes](../cmd/bedrock-pack-archive/NAVIGATION.md)
   only for separately authorized acquisitions. Release validation stops
   at spawn and cannot establish coverage of child routes.
2. Parse each `archive-index.jsonl` line as one observation. Reconcile
   `capture_id`, `captured_at`, `generator_version`, `generator_commit`,
   `target_name` and `target_selector` against the source. Follow
   `source_sequence` and `hop` to the archive event. Verify the selected
   ZIP against `archive_sha256`. Do not compare a folder digest to a ZIP
   digest.
3. Resolve `output_directory` as a single local folder below the server
   root. Reject escapes, symlinks, missing directories and conflicting
   mappings. Inspect root and nested pack manifests, `pack_uuid`,
   `pack_version`, `pack_name`, `encrypted_at_source` and all listed
   `contents_json` paths. Recount `per_file_key_count` without printing
   keys. Compare the extracted bytes with the source or a clean reimport.
   Flag orphan folders and partial staging directories separately.
4. Assign a server and mode using the selector, current menu evidence,
   transfer and subsequent offer together. `navigation_path` describes
   the attempted route. `experience_path` can say `Hub` on the initial
   hop even when a child was requested. Neither a timestamp nor a hop
   number proves a particular child was reached. Preserve ambiguous rows
   for review. Keep independent Experience targets separate.
5. Reconcile expected routes and offered packs against observed results.
   Distinguish complete, partial, no follow-up, blocked and unobserved
   outcomes. Record the first failing step and relevant event sequences
   privately. Investigate capture or importer errors with a synthetic
   reproduction before trying another live session.

## 3. Resolve the repository and folder

Check the existing repositories and their intake guidance in NhanAZ-Assets
before assigning a destination. Record the evidence and mapping privately.
Use the current authenticated discovery catalog, menu labels and actions,
transfer destination and subsequent pack offer together when investigating a
possible child. A display name, similar pack name or separate selector alone
does not establish ownership or a parent relationship.

- For a confirmed independent server, plan a new private repository under
  NhanAZ-Assets if no matching repository already exists. Snowball Showdown
  and HappyBedrock are independent servers as identified by the maintainer.
  Verify Snowball Showdown's current selector before collection. HappyBedrock
  uses the supplied direct endpoint, not an assumed Experience selector.
- For a confirmed child or mode, use a folder in the existing parent server's
  repository, following its existing layout and index conventions. CubeCraft
  modes are an example of a shared parent. Preserve the route evidence even
  when the initial offer comes from the parent lobby.
- If evidence remains ambiguous, ask the developer which server owns the
  route before creating a repository or assigning a folder. Keep unresolved
  observations local and do not publish them as a confirmed mapping.

Repository creation and uploads are separate remote actions requiring explicit
authorization. Verify private visibility and the intended owner before any
upload. Do not assume that a historical repository layout grants permission
to redistribute packs.

## 4. Prepare a private snapshot

Group observations by logical server and mode. Reuse identical content
by name and archive hash within its scope while retaining each observation's
provenance. Keep same-name revisions with different hashes distinct.
Use the newest **complete** set for each scope. Never replace a known
complete set with a partial batch, treat an absent route as deletion, or
mix old and new packs into an apparently complete run. Retain prior
snapshots and identify unchanged, changed, new and unresolved sets.

Stage only approved files. Check the staged inventory against the plan
and scan for authentication state, raw captures, logs, unrelated files
and secrets. Treat contents manifests with keys as sensitive. Retain
them only in authorized private storage. Produce checksums and a private
inventory that can reconstruct each observation and its source.
Audio assets, sound banks and filenames containing music-related words do
not by themselves establish a reason to exclude an otherwise approved pack.
Do not introduce a blanket audio filter or mark a pack incomplete on that
basis. If a concrete applicable restriction prevents storage, record the
specific reason and the affected scope privately. Private visibility does
not change applicable rights or handling restrictions.

## 5. Verify and close

No upload is automatic. Any separately authorized remote operation must
verify the destination identity and private visibility first. Use unique,
immutable snapshot identifiers. Never overwrite an earlier tag, force a
ref or delete history. Verify the stored file list and hashes from an
independent read before marking the handoff complete.

Report only aggregate counts, revision, verification status and outstanding
limitations in a public-safe summary. Keep the detailed inventory private.
An unavailable destination or a checksum mismatch leaves the handoff
pending. For a published release, return to [release cleanup](releasing.md)
only after required preservation checks succeed.

After a successful independently verified handoff, remove task-created local
staging copies, derived packs and temporary authentication copies that are no
longer needed, unless the maintainer explicitly requests retention. Resolve
and check each cleanup target against the approved working directories first.
Never delete pre-existing inputs, cited capture evidence or unverified unique
artifacts as part of routine cleanup. For pending items, report what remains
and why, and obtain a disposition if preservation or deletion is unclear.
