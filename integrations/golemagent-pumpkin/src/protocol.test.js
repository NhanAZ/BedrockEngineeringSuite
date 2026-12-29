import test from "node:test";
import assert from "node:assert/strict";
import { executeAction } from "./actions.js";
import { adapterID, adapterSchema, validateEnvelope, validateArgs } from "./protocol.js";

test("envelope rejects stale identity and deadlines", () => {
  const id = "11111111-1111-4111-8111-111111111111";
  const msg = { schema: adapterSchema, adapter_id: adapterID, boot: "current",
    transport_id: id, deadline_unix_ms: 2000, request: { id, op: "list" } };
  validateEnvelope(msg, id, "current", 1000);
  for (const [change, code] of [
    [{ boot: "old" }, "identity_mismatch"], [{ adapter_id: "other" }, "identity_mismatch"],
    [{ deadline_unix_ms: 1000 }, "deadline_exceeded"],
    [{ deadline_unix_ms: 601001 }, "invalid_argument"],
    [{ request: {} }, "invalid_argument"],
  ]) assert.throws(() => validateEnvelope({ ...msg, ...change }, id, "current", 1000), e => e.code === code);
});

test("actions use only supported typed arguments", () => {
  assert.throws(() => validateArgs("spawn", {}), e => e.code === "unsupported_action");
  for (const args of [{ x: "1", y: 2, z: 3 }, { x: null, y: 2, z: 3 },
    { x: 1, y: 2, z: Infinity }, { x: 1, y: 2, z: 3, extra: true }])
    assert.throws(() => validateArgs("teleport", args), e => e.code === "invalid_argument");
  assert.throws(() => validateArgs("subscribe", { class: "Unknown" }), e => e.code === "invalid_argument");
  validateArgs("teleport", { x: 1, y: 2, z: 3 });
});

test("existing player actions use and release server resources", async () => {
  const released = [];
  const world = { [Symbol.dispose]() { released.push("world"); } };
  const player = {
    getName: () => "Tester", getHealth: () => 20, getPosition: () => [1, 2, 3],
    getWorld: () => world,
    async teleport(pos, yaw, pitch, w) { assert.deepEqual(pos, [4, 5, 6]); assert.equal(w, world); },
    [Symbol.dispose]() { released.push("player"); },
  };
  const server = { getAllPlayers: () => [player], getPlayerByName: n => n === "Tester" ? player : undefined };
  const agent = { subscriptions: new Set(), events: [], eventSequence: 0 };
  assert.deepEqual(await executeAction(agent, server, { op: "list" }), ["Tester"]);
  assert.deepEqual(await executeAction(agent, server, { op: "state", player: "Tester" }),
    { name: "Tester", online: true, alive: true, health: 20, position: { x: 1, y: 2, z: 3 } });
  assert.deepEqual(await executeAction(agent, server,
    { op: "teleport", player: "Tester", args: { x: 4, y: 5, z: 6 } }), { success: true });
  assert.deepEqual(released, ["player", "player", "world", "player"]);
  await assert.rejects(executeAction(agent, server, { op: "state", player: "Missing" }),
    e => e.code === "invalid_argument");
  assert.deepEqual(await executeAction(agent, server, { op: "subscribe", args: { class: "PlayerJoinEvent" } }),
    { class: "PlayerJoinEvent", after: 0 });
  assert.ok(agent.subscriptions.has("PlayerJoinEvent"));
});
