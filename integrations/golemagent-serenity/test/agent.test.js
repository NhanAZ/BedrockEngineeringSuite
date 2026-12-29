import test from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as path from "node:path";
import * as os from "node:os";
import { randomUUID } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";
import { createGolemAgentPlugin } from "../plugin.mjs";
import { adapterSchema } from "../../golemagent-js/protocol.mjs";

class Plugin {}
class Vector3f {
  constructor(x, y, z) { Object.assign(this, { x, y, z }); }
}
async function call(root, boot, op, player = "", args = {}, cancel = false) {
  const id = randomUUID(), requests = path.join(root, "requests");
  const msg = { schema: adapterSchema, adapter_id: "serenity", boot, transport_id: id,
    deadline_unix_ms: Date.now() + 10000, request: { id, op, player, args } };
  if (cancel) fs.writeFileSync(path.join(requests, id + ".cancel"), "cancelled");
  fs.writeFileSync(path.join(requests, id + ".tmp"), JSON.stringify(msg));
  fs.renameSync(path.join(requests, id + ".tmp"), path.join(requests, id + ".json"));
  const response = path.join(root, "responses", id + ".json");
  for (let i = 0; i < 200; i++) {
    if (fs.existsSync(response)) return JSON.parse(fs.readFileSync(response, "utf8"));
    await delay(25);
  }
  throw new Error("Mailbox timeout");
}
test("Serenity plugin handles existing players, events and restart", async () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "golem-serenity-"));
  const player = { username: "Steve", isAlive: true, position: new Vector3f(1, 64, 3),
    async teleport(position) { assert.ok(position instanceof Vector3f); this.position = position; } };
  const server = { currentTick: 42n, getPlayers: () => [player],
    getPlayerByUsername: name => name === player.username ? player : null };
  const options = { Plugin, Vector3f, coreVersion: "0.8.21", directory: root };
  const plugin = createGolemAgentPlugin(options);
  plugin.serenity = server;
  try {
    await plugin.onStartUp();
    const ready = JSON.parse(fs.readFileSync(path.join(root, "ready.json")));
    const boot = ready.boot;
    assert.equal(ready.adapter.id, "serenity");
    assert.deepEqual((await call(root, boot, "list")).result, ["Steve"]);
    assert.equal((await call(root, boot, "isOnline", "Missing")).result, false);
    assert.equal((await call(root, boot, "teleport", "Steve", { x: 4, y: 70, z: 6 })).ok, true);
    assert.deepEqual((await call(root, boot, "state", "Steve")).result,
      { name: "Steve", online: true, alive: true, position: { x: 4, y: 70, z: 6 } });
    assert.equal((await call(root, boot, "teleport", "Steve", { x: "bad", y: 1, z: 2 })).failure.code, "invalid_argument");
    assert.equal((await call(root, "old", "list")).failure.code, "identity_mismatch");
    assert.equal((await call(root, boot, "list", "", {}, true)).failure.code, "cancelled");
    assert.equal((await call(root, boot, "spawn")).failure.code, "unsupported_action");
    await call(root, boot, "subscribe", "", { class: "PlayerChatEvent" });
    plugin.onPlayerChat({ player });
    assert.deepEqual((await call(root, boot, "events")).result.events[0],
      { sequence: 1, class: "PlayerChatEvent", player: "Steve", cancelled: false, phase: "before_delivery" });
    const journal = fs.readFileSync(path.join(root, "journal-" + boot + ".jsonl"), "utf8").trim().split("\n").map(JSON.parse);
    journal.forEach((row, index) => { assert.equal(row.sequence, index + 1); assert.equal(row.tick, 42); });
    await plugin.onShutDown();
    assert.equal(fs.existsSync(path.join(root, "ready.json")), false);
    await plugin.onStartUp();
    assert.notEqual(JSON.parse(fs.readFileSync(path.join(root, "ready.json"))).boot, boot);
  } finally { await plugin.onShutDown(); fs.rmSync(root, { recursive: true, force: true }); }
  assert.throws(() => createGolemAgentPlugin({ ...options, coreVersion: "other" }), /Unsupported/);
});
