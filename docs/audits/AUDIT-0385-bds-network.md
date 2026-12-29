# AUDIT-0385 - Golem network sessions against BDS

- Commit subject: `test(golem): validate network sessions against BDS`
- Server: official stable BDS 1.26.71.1, Windows amd64
- Archive SHA-256: `eb4e3845b3d4bb31b4bbb520fa0c102e4106e2f94df3dd9b17dc57273d2d29ed`
- Client: bundled `stable-1.26.71`, protocol 2259

The opt-in integration test ran against two newly created local instances
using the authorized cached account. Both completed authenticated login and
reached spawn through NetherNet. The first offered no custom packs. The second
offered a synthetic resource pack and the client observed its identity,
version, data information and chunk transfer. Login, play status, pack
negotiation and start-game packets were observed. The test closed each client
and stopped each server after spawn. No retail client or server-side Golem
adapter was tested.

The server reported a TCP signaling listener at its configured server port.
An earlier RakNet attempt timed out and an unauthenticated NetherNet offer
failed before game login. These attempts do not establish behavior for other
BDS versions. Current lifecycle checks probe UDP ports only. TCP conflict
detection remains to be addressed before CLI integration.

The test is opt-in because it downloads official server software and requires
an authorized account and external authentication services. No credentials,
server binaries or live captures are committed. Linux and other BDS versions
remain untested here.
