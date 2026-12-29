import test from "node:test";
import assert from "node:assert/strict";
import * as fs from "node:fs";
import * as path from "node:path";
import * as os from "node:os";
import { EventEmitter } from "node:events";
import { randomUUID } from "node:crypto";
import { setTimeout as delay } from "node:timers/promises";
import { attachGolemAgent } from "../agent.js";
import { adapterSchema } from "../../golemagent-js/protocol.mjs";

class Vector {
  constructor(x, y, z) { Object.assign(this, { x, y, z }); }
  getX() { return this.x; }
  getY() { return this.y; }
  getZ() { return this.z; }
  withX(x) { return new Vector(x, this.y, this.z); }
  withY(y) { return new Vector(this.x, y, this.z); }
  withZ(z) { return new Vector(this.x, this.y, z); }
}
class Server extends EventEmitter {
  constructor() {
    super();
    let position = new Vector(1, 65.62, 3);
    const player = { getPosition: () => position, getFeetY: () => position.y - 1.62, getHealth: () => 20 };
    this.session = { identity: { name: "Steve" }, getPlayer: () => player,
      setPlayerPosition: async ({ position: p, type }) => { assert.equal(type, "teleport"); position = p; } };
  }
  getVersion() { return "0.30.3"; }
  getTick() { return 10; }
  getSessionManager() { return { getSessions: () => [this.session] }; }
}
async function call(root, boot, op, player = "", args = {}, options = {}) {
  const id = randomUUID(), requests = path.join(root, "requests");
  const msg = { schema: adapterSchema, adapter_id: "jsprismarine", boot,
    transport_id: id, deadline_unix_ms: Date.now() + 10000, request: { id, op, player, args } };
  if (options.cancel) fs.writeFileSync(path.join(requests, id + ".cancel"), "cancelled");
  fs.writeFileSync(path.join(requests, id + ".tmp"), JSON.stringify(msg));
  fs.renameSync(path.join(requests, id + ".tmp"), path.join(requests, id + ".json"));
  const response = path.join(root, "responses", id + ".json");
  for (let i = 0; i < 200; i++) {
    if (fs.existsSync(response)) return JSON.parse(fs.readFileSync(response, "utf8"));
    await delay(25);
  }
  throw new Error("Mailbox timeout");
}
test("embedded server mailbox handles actions, events and restart", async () => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), "golem-jsprismarine-"));
  const server = new Server();
  let agent;
  try {
    agent = attachGolemAgent(server, root);
    const ready = JSON.parse(fs.readFileSync(path.join(root, "ready.json")));
    assert.equal(ready.adapter.id, "jsprismarine");
    const boot = ready.boot;
    assert.deepEqual((await call(root, boot, "list")).result, ["Steve"]);
    assert.equal((await call(root, boot, "teleport", "Steve", { x: 4, y: 70, z: 6 })).ok, true);
    const pos = (await call(root, boot, "position", "Steve")).result;
    assert.equal(pos.x, 4); assert.ok(Math.abs(pos.y - 70) < 0.001);
    assert.equal((await call(root, boot, "teleport", "Steve", { x: "bad", y: 1, z: 2 })).failure.code, "invalid_argument");
    assert.equal((await call(root, "old", "list")).failure.code, "identity_mismatch");
    assert.equal((await call(root, boot, "list", "", {}, { cancel: true })).failure.code, "cancelled");
    assert.equal((await call(root, boot, "spawn")).failure.code, "unsupported_action");
    await call(root, boot, "subscribe", "", { class: "PlayerJoinEvent" });
    server.emit("playerSpawn", { getIdentity: () => ({ name: "Steve" }), isCanceled: () => false });
    assert.equal((await call(root, boot, "events")).result.events[0].class, "PlayerJoinEvent");
    const journal = fs.readFileSync(path.join(root, "journal-" + boot + ".jsonl"), "utf8")
      .trim().split("\n").map(JSON.parse);
    journal.forEach((row, index) => assert.equal(row.sequence, index + 1));
    await agent.close();
    assert.equal(server.listenerCount("playerSpawn"), 0);
    assert.equal(fs.existsSync(path.join(root, "ready.json")), false);
    agent = attachGolemAgent(server, root);
    assert.notEqual(JSON.parse(fs.readFileSync(path.join(root, "ready.json"))).boot, boot);
  } finally {
    if (agent) await agent.close();
    fs.rmSync(root, { recursive: true, force: true });
  }
});
test("rejects unsupported server versions", () => {
  assert.throws(() => attachGolemAgent({ getVersion: () => "other" }, "."), /Unsupported/);
});
