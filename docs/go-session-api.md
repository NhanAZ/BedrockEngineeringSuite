# Go client sessions

The `api/session/v1` package opens a Bedrock client session and exposes ordered,
read-only observations. Select an exact ID from `session.Profiles()` before
connecting. The bundled adapter currently provides `stable-1.26.71`, game
version 1.26.71, protocol 2259. An unknown or empty ID is rejected. This API
version and the Bedrock profile are independent versions.

```go
package main

import (
    "context"
    "errors"
    "fmt"
    "time"

    session "github.com/NhanAZ/BedrockEngineeringSuite/api/session/v1"
)

func main() {
    ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
    defer cancel()
    client, err := session.Connect(ctx, session.Options{
        ProfileID: "stable-1.26.71",
        Target: session.Target{Address: "127.0.0.1:19132"},
        Authentication: session.Authentication{OfflineName: "TestClient"},
    })
    if err != nil { fmt.Println(err); return }
    defer client.Close()
    for {
        observation, err := client.Next(ctx)
        if err != nil {
            if !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, session.ErrClosed) {
                fmt.Println(err)
            }
            return
        }
        fmt.Println(observation.Sequence, observation.Kind)
    }
}
```

Use a host-owned `oauth2.TokenSource` for authenticated servers and exact
Experience names. An offline name is for a server configured to accept offline
clients. The package does not store accounts or captures. The connection context
controls the entire session lifetime. `ConnectTimeout` defaults to 30 seconds.
`Close` is idempotent. `Next` drains queued observations after closure, then
returns the terminal error. Cancellation of a `Next` call alone leaves the
session open. Use `errors.As` for `*session.Error` and `errors.Is` for its cause.

`ObservePackets` opts into post-transport packet payloads, including login and
resource-pack negotiation. These may contain credentials or private data.
The queue defaults to 256 observations, accepts at most 4096, and is bounded to
32 MiB of payloads. Individual packet payloads over 4 MiB are omitted and
marked. `Stats` exposes dropped observations and omitted payloads. Sequence gaps
indicate loss. Forms and server messages may also contain private information.
The adapter performs normal protocol negotiation and stationary input heartbeats.
Transfer following is disabled by default. No arbitrary packet send API is exposed.

`ConnectWith` accepts an `Adapter` for a host-provided implementation. Such an
adapter must advertise exact profiles, honor cancellation and own the session
resources until closure. Its observations must be safe for the caller to retain.

## Building a Go consumer

The suite uses patched, in-tree gophertunnel and go-raknet modules. Go ignores
`replace` directives in dependency modules. Use a checkout at the same revision
as the suite module and add the corresponding replacements to the **host's**
`go.mod`. For example, with the checkout at `/path/to/suite`

```sh
go mod edit -replace=github.com/sandertv/gophertunnel=/path/to/suite/third_party/gophertunnel
go mod edit -replace=github.com/sandertv/go-raknet=/path/to/suite/third_party/go-raknet
```

The host can also replace `github.com/NhanAZ/BedrockEngineeringSuite` with that
checkout during development. A plain `go get` without the matching replacements
does not build the bundled adapter. Keep the checkout and selected module
revision aligned when upgrading. The [agent API](agent-api.md) offers a separate
executable-based interface for hosts that cannot use these Go replacements.

The [Go listener API](go-listener-api.md) uses the same dependency setup.

Run the self-contained [loopback example](../examples/go-session/main.go) with
`go run ./examples/go-session` from the suite checkout. It creates an offline
listener and client, starts a minimal world and observes a server text packet.
