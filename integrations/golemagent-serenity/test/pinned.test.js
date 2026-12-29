import test from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as path from "node:path";
import * as os from "node:os";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";
import { randomUUID } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";
import { adapterSchema } from "../../golemagent-js/protocol.mjs";

test("pinned Serenity pipeline starts and binds the plugin", {
  skip: !process.env.BDP_GOLEM_TEST_SERENITY_HOST,
}, async () => {
  const host = path.resolve(process.env.BDP_GOLEM_TEST_SERENITY_HOST);
  const require = createRequire(path.join(host, "package.json"));
  const { Serenity, WorldEvent } = require("@serenityjs/core");
  const { Pipeline } = require("@serenityjs/plugins");
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "golem-serenity-host-"));
  const previous = process.cwd();
  let pipeline, server;
  try {
    process.chdir(root);
    server = new Serenity();
    const plugins = path.join(root, "plugins"), pluginDir = path.join(plugins, "golem-agent");
    const mailbox = path.join(root, "mailbox");
    fs.mkdirSync(pluginDir, { recursive: true });
    fs.writeFileSync(path.join(pluginDir, "package.json"), JSON.stringify({ name: "golem-agent", main: "index.cjs" }));
    const factory = fileURLToPath(new URL("../plugin.mjs", import.meta.url));
    fs.writeFileSync(path.join(pluginDir, "index.cjs"),
      `const host = require("node:module").createRequire(${JSON.stringify(path.join(host, "package.json"))});
const { Plugin } = host("@serenityjs/plugins"), { Vector3f } = host("@serenityjs/protocol");
const { version: coreVersion } = host("@serenityjs/core/package.json");
exports.default = require(${JSON.stringify(factory)}).createGolemAgentPlugin({ Plugin, Vector3f, coreVersion, directory: ${JSON.stringify(mailbox)} });`);
    pipeline = new Pipeline(server, { path: plugins, commands: false, initialize: false });
    pipeline.initialize();
    await pipeline.start();
    const ready = JSON.parse(fs.readFileSync(path.join(mailbox, "ready.json")));
    assert.equal(ready.adapter.server.version, "0.8.21");
    assert.deepEqual(server.getPlayers(), []);
    const id = randomUUID(), requests = path.join(mailbox, "requests");
    const msg = { schema: adapterSchema, adapter_id: "serenity", boot: ready.boot,
      transport_id: id, deadline_unix_ms: Date.now() + 10000,
      request: { id, op: "subscribe", args: { class: "PlayerJoinEvent" } } };
    fs.writeFileSync(path.join(requests, id + ".json"), JSON.stringify(msg));
    const response = path.join(mailbox, "responses", id + ".json");
    for (let i = 0; i < 200 && !fs.existsSync(response); i++) await delay(25);
    assert.equal(JSON.parse(fs.readFileSync(response)).ok, true);
    server.emit(WorldEvent.PlayerJoin, { player: { username: "Steve" } });
    const journal = fs.readFileSync(path.join(mailbox, "journal-" + ready.boot + ".jsonl"), "utf8");
    assert.ok(journal.includes('"class":"PlayerJoinEvent","player":"Steve"'));
  } finally {
    if (pipeline) await pipeline.stop();
    if (server) await server.stop();
    process.chdir(previous);
    fs.rmSync(root, { recursive: true, force: true });
  }
});
