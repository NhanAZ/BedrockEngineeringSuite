# Go listener sessions

`api/listener/v1` wraps the bundled RakNet listener for server integrations.
Select an exact profile from `api/session/v1.Profiles()`. The listener accepts
only the bundled profile and enables account authentication by default.
`AllowOffline` is intended for explicitly controlled offline test servers.
The host supplies the bind address, owns account policy and runs the game loop.
See [Go client sessions](go-session-api.md#building-a-go-consumer) for the
required Go module replacements.

```go
ctx, cancel := context.WithCancel(context.Background())
defer cancel()
l, err := listener.Listen(ctx, listener.Options{
    ProfileID: session.Profiles()[0].ID,
    Address: "127.0.0.1:19132",
    AllowOffline: true,
})
if err != nil { return err }
defer l.Close()
client, err := l.Accept(ctx)
if err != nil { return err }
defer client.Close()
identity := client.Identity()
// Pass client.Connection() to the host's game loop and call StartGameContext
// when the host's world is ready. Coordinate all reads and writes there.
_ = identity
```

`Accept` waits for a completed login. Cancelling an individual `Accept` or
`Next` call leaves the listener running. Cancelling the listener context or
calling `Close` closes pending and accepted connections. `Identity` reports
whether the login was authenticated. Offline identities are unverified.
The underlying `minecraft.Conn` is provided explicitly for the host's server
implementation. This wrapper does not implement a world or persist captures.

Set `ObservePackets` to receive post-transport packets with source and
destination addresses, including login traffic. These can contain credentials
and private information. `Next` returns copies from a listener-wide queue.
Sequence gaps and `Stats.Dropped` report loss. Payloads over 4 MiB are marked
omitted, and queued payloads are bounded to 32 MiB. The default queue holds 256
observations and can be set up to 4096. The host decides whether and how to
persist any observation.

An optional `Golem` attachment implements `Run(context.Context) error`, as does
the existing Dragonfly Golem agent. Create the agent with the host's world and
private mailbox before listening. The listener runs it with the listener's
lifetime. An unexpected exit stops the listener and is reported by `Accept`.
After `Close`, call `WaitGolem` before releasing the world or mailbox. The
attachment must respect cancellation. No mailbox or account data is created by
the listener itself.
