# Vedrock Golem compatibility

The reviewed [Vedrock 0.2.0 revision](https://github.com/bedrock-v/Vedrock/commit/c6decc6507832ec88d83515c829ce88d83366594)
is MIT licensed. Its [module manifest](https://github.com/bedrock-v/Vedrock/blob/c6decc6507832ec88d83515c829ce88d83366594/v.mod)
requires protocol 1.4.3, which advertises Bedrock protocol 2259.

The public [server API](https://github.com/bedrock-v/Vedrock/blob/c6decc6507832ec88d83515c829ce88d83366594/server/server.v)
exposes construction, run, close and player count. The server owns its
world privately. Its join and quit paths create and remove session players
inside world transactions. The public [world API](https://github.com/bedrock-v/Vedrock/blob/c6decc6507832ec88d83515c829ce88d83366594/server/world/entity.v)
supports typed entity references, and the [session API](https://github.com/bedrock-v/Vedrock/blob/c6decc6507832ec88d83515c829ce88d83366594/server/session/session.v)
exposes a player constructor. Neither supplies access to the running
server's world or a supported plugin lifecycle. P2-A19 remains blocked
until such an extension surface and P1-B03 conformance can be verified.
No server-side adapter is shipped.

## Network workflow

Vedrock's [NetherNet listener](https://github.com/bedrock-v/Vedrock/blob/c6decc6507832ec88d83515c829ce88d83366594/server/network/nethernet.v)
supports a loopback signaling address. The [fixture](../../integrations/golem-vedrock-network/fixture.v)
uses that configuration in an isolated working directory, with an offline
identity for this local test only. The existing Golem network client uses
the local NetherNet transport. A literal CLI `HOST:PORT` selects RakNet,
so it cannot address this listener directly.

On Windows, V 0.5.3 `c5e0272` and LLVM-MinGW compiled the pinned server and
fixture. The installed protocol revision was
`b7405a4b27d87db2777cecabf1a16f441350714f` at tag 1.4.3.
NetherNet, WebRTC and NBT revisions were
`5f64e944be460882ced1d5e673c79e6b3de351b6`,
`0123a8fffed73829f3c828b4cdd67b55df0990b4` and
`abafc0bc88d29f0bb0b7220acb2ab2715fa81fc1`.
Three consecutive Golem test runs observed login, pack negotiation and spawn
with zero packs.
It did not authenticate an Xbox account or exercise server-side actions.

To repeat, clone the pinned revision into an isolated directory, install
its V dependencies, and copy the fixture into that checkout as
`golem_network_fixture.v`. Build it with
`v -cc gcc -o <absolute-fixture-executable> golem_network_fixture.v`.
The upstream [Windows build guide](https://github.com/bedrock-v/Vedrock/blob/c6decc6507832ec88d83515c829ce88d83366594/docs/windows_openssl.md)
describes OpenSSL requirements. Set `BES_VEDROCK_TEST_EXECUTABLE` to the
absolute executable path and run
`go test ./internal/golemnet -run '^TestVedrockNetwork$' -count=1 -v`.
The test starts and stops the fixture and creates a temporary identity.
Use the fixture built from the pinned source only. The test is skipped
when the environment variable is absent.
