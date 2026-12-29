# AUDIT-0389 - GolemAgent server conformance

- Commit subject: `test(golem): cover migrated PMMP adapters`

The opt-in test builds a disposable world, checks the server PHAR's Git stamp
and expected runtime identity, runs both action fixtures, and restarts the
server. The test checks private mailbox directory permissions, rejects
out-of-directory scripts, interrupts a request, and verifies that an old-boot
request cannot execute after restart. It verifies journal sequence, monotonic
time, boot identity and recorded script source hashes.

Both pinned builds passed on Windows with PHP 8.4.28. Each passed 74 action
checks and 25 behaviour checks. The Windows ACL check covers common broad
write principals. It does not certify every inherited permission. POSIX mode
checks are present and remain untested on this host.

| Artifact | SHA-256 |
| --- | --- |
| PocketMine-MP 6a7cc02e9dff59b69241aa0bcffdb9903ce86beb, build 9999 | `87f02c119abbd5c562dbad930ef7be1ba75de88e29db000b92351b3c728d951b` |
| Axolotl-PM 31a62bd1ae75f2a41dc98f2b18da5fe367bf4f21, build 9999 | `8c9be544e22a2bc8e10e6f9e474fe2e3a0d2515952bc76352c0bedf4eb5ef859` |
| Patched Golem 0.7.0 | `95ce872ef684616012aefdef29ada7cd1a3b7c752cb0ca3f106d07cb27024f5e` |
| GolemAgent 0.2.1 | `a4d8d084b098195e408ef9b52dae49774b361db467a540f3c2e47bfdbc840d24` |

The test exposed a malformed mailbox file disabling the plugin. The companion
now retains rejected files, journals the reason and continues processing.
Duplicate request files cannot overwrite previously claimed evidence. The
synthetic PHP fixture covers invalid filenames, JSON, size, identity and
duplicates. The live tests cover malformed JSON and recovery.

Build and invocation instructions are in the [conformance guide](../golem-adapter.md#conformance-checks).
The sessions exercise server-side simulation. Network login, retail rendering
and resource-pack downloads were not tested. Server builds, worlds and
journals remain outside Git.
