# GolemAgent server adapter

GolemAgent is the PocketMine-MP and Axolotl-PM adapter for Bedrock Engineering Suite's Golem workflows. It creates server-side simulated players for local development and test servers. It does not connect to a Bedrock server over RakNet.

The source, test fixtures, example, runtime lock and compatibility patch are maintained in this repository. The former standalone repository is archived, and its README points to this path.

## Build

From the suite root, use the pinned build helper to fetch and verify the Golem runtime, apply the reviewed compatibility patch, then build both PHAR files:

```powershell
./tools/build-golemagent.ps1
```

The default outputs are written to `bin/golemagent`. The build workspace is `.local/golemagent-build`. The script reuses an existing runtime checkout only when it is clean and at the pinned revision. It stops if that checkout has local changes or uses another revision. Existing output files are preserved and cause the script to stop. PHP 8.4 or newer and Git are required. See [the Golem guide](../../docs/golem.md) for server setup and use.

The adapter build can also be run by itself after a compatible runtime is installed:

```powershell
php -d phar.readonly=0 integrations/golemagent/build.php bin/GolemAgent.phar
```

The Golem runtime must match the revision, patch and every SHA-256 entry in `runtime-lock.json`. A different runtime is rejected by the plugin at startup.

For release artifacts, run `./tools/package-golem-release.ps1` from the suite
root. It builds both PHARs and a source ZIP with notices and hashes, then
rebuilds the PHARs from the ZIP and checks byte equality. PHP's Phar and Zip
extensions are required. See [release build instructions](RELEASE.md) and the
[suite release workflow](../../docs/releasing.md).

## Validation

The repository quality gate lints the plugin PHP, runs the deterministic personality checks, builds a temporary adapter PHAR and verifies its required files. `tests/smoke.php` and `tests/behaviour-smoke.php` need a disposable PocketMine-MP or Axolotl-PM server with the pinned Golem runtime. They are not server-independent tests.

## Security and licensing

Anyone who can write to the plugin data directory can submit actions with server authority. PHP scenario files run with plugin-level authority and are not sandboxed. Keep the data directory private and use a disposable server and world.

GolemAgent source is licensed under GPL-3.0-or-later through the suite root license. The pinned `achedon12/golem` runtime is separately licensed under MIT. Its complete notice is in `GOLEM-LICENSE.txt`. The source revision and patch are recorded in `runtime-lock.json` and `golem-0.7.0.patch`.
