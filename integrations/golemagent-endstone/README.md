# Endstone GolemAgent

The Python plugin targets Endstone 0.11.18 and Bedrock protocol 2259. The [pinned source](https://github.com/EndstoneMC/endstone/commit/7b49e46d85e39fcd3a1d0ac4a6c47399209fff1b) has the same Git tree as the 0.11.18 release tag. The plugin checks the installed package and protocol versions. A published wheel does not expose the full source revision at runtime.

## Build and install

Build the wheel with Python 3.11 or newer. Install it in the same virtual environment as Endstone.

```powershell
python -m pip wheel --no-deps --wheel-dir C:/build ./integrations/golemagent-endstone
python -m pip install endstone==0.11.18 C:/build/endstone_golem_agent-0.1.0-py3-none-any.whl
```

Start the matching Endstone server from that environment. The private mailbox is under the plugin's data folder, normally `plugins/golem_agent/mailbox`. Pass it to `golem --data`. On Windows the plugin uses the current user's SID to restrict mailbox permissions.

## Supported operations

The Endstone API exposes existing online players. This adapter advertises `list`, `capabilities`, `subscribe`, `events`, `state`, `position`, `isOnline`, `isAlive`, `teleport` and `health`. It does not create a player or simulate login. Supported events are `PlayerJoinEvent`, `PlayerQuitEvent`, `PlayerChatEvent` and `PlayerTeleportEvent`. Events record metadata at the plugin's handler priority and omit chat content.

Teleport and health changes affect the selected real player. Use a disposable server and an explicitly selected test player. The mailbox and journal contain player names and must remain private.

## Conformance

Prepare a clean Endstone virtual environment with this plugin installed and a pristine BDS 1.26.71 server directory downloaded by Endstone. Set the following paths to those local inputs.

```powershell
$env:BDP_GOLEM_TEST_ENDSTONE_PYTHON = 'C:/build/venv/Scripts/python.exe'
$env:BDP_GOLEM_TEST_ENDSTONE_SERVER = 'C:/build/pristine-bds'
go test -count=1 -run '^TestPinnedEndstoneConformance$' -v ./internal/golem
```

The Windows test copies the server into a temporary directory, keeps online authentication enabled, and does not change Windows loopback exemptions. BDS binds ephemeral ports on its available interfaces during the test. Synthetic Python tests cover player actions and event order. The real server test covers plugin loading, mailbox requests, subscriptions, cancellation and restart without a connected player. It does not verify live player actions. See [the audit](../../docs/audits/AUDIT-0399-endstone-adapter.md).
