# Rebuilding the Golem server adapter

This source archive contains the companion, the patched Golem runtime files
listed in the lock, the build scripts and the relevant license notices.
`SOURCE-PROVENANCE.json` records the SHA-256 of each source file. Verify the
archive against the release checksum before extracting it.

With PHP 8.4 or newer and the Phar extension, run these commands from the
extracted archive root. Choose output paths that do not already exist.

```sh
php -d phar.readonly=0 integrations/golemagent/build-runtime.php runtime Golem.phar
php -d phar.readonly=0 integrations/golemagent/build.php GolemAgent.phar
php integrations/golemagent/tests/runtime-package.php Golem.phar
php integrations/golemagent/tests/package.php GolemAgent.phar
```

The runtime is separately licensed under MIT. The companion is distributed
under GPL-3.0-or-later. Install both PHARs in a disposable PocketMine-MP or
Axolotl-PM server's plugins directory. The mailbox grants server authority to
its writers. Keep it private.

The suite's conformance test covers the pinned PocketMine-MP and Axolotl-PM
revisions in the source repository's Golem adapter guide. Other versions and
network client behavior remain unverified.
