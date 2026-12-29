# Chorus GolemAgent

This Rust Bevy plugin attaches the Golem v2 mailbox to a host-owned
[Chorus application](https://github.com/bedrock-crustaceans/chorus/commit/97b309963b2723fac9eb5fd634a595b59a47d4c1).
Use the same pinned Chorus Git revision and Bevy version as the adapter in the
host. The adapter operates on existing player entities. It does not create
network sessions or simulated players.

## Installation

Add this directory as a path dependency in the host and add the plugin to the
Chorus application before running it.

```rust
use chorus::prelude::*;
use golemagent_chorus::GolemAgentPlugin;

fn main() {
    App::new()
        .add_plugins(ServerPlugins)
        .add_plugins(GolemAgentPlugin::new("private-golem-mailbox"))
        .run();
}
```

Use an absolute directory path in production and pass it to `golem --data`.
Restrict the directory to the trusted operator and server account using OS
permissions. Unix directories must be owner-only. On Windows the host must
provide a private inherited ACL. Mailbox access grants authority over existing
players. After a crash, remove `agent.lock` only after confirming the previous
host has stopped.

## Behavior

The adapter supports capabilities, list, state, position, isOnline, isAlive
and teleport. It subscribes to Chorus join, quit and chat messages, excluding
chat text. Event order reflects observation by the adapter. Independent Bevy
message streams do not establish a global source order. Teleport uses the
server's entity command and reports completion of that command. Verify the
resulting position separately. Spawn, reset, chat injection and teleport
subscriptions are unsupported.

Messages are limited to 1 MiB, the journal to 64 MiB and request directory
scans to 4096 entries. Requests, responses and journals remain on disk.
Stop the host and clients before cleaning old artifacts.

## Verification

Run `cargo fmt --check`, `cargo test --locked` and
`cargo clippy --locked --all-targets -- -D warnings` from this directory.
Set `BDP_GOLEM_CHECK_CHORUS=1` when running `tools/quality.ps1` to
include these checks in the project gate. They require a Rust toolchain
and a working native C/C++ linker. The locked dependency graph is large.
The conformance test creates a disposable Bevy application with synthetic
player entities and exercises the actual mailbox and Chorus APIs. It does
not establish network login, resource-pack or rendering compatibility.
See [the audit](../../docs/audits/AUDIT-0406-chorus-adapter.md).
