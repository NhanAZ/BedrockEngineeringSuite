import { Plugin, registerPlugin } from "@pumpkinmc/pumpkin-api-ts";
import { getDirectories } from "wasi:filesystem/preopens@0.3.0";
import { now as monotonicNow } from "wasi:clocks/monotonic-clock@0.3.0";
import { getRandomBytes } from "wasi:random/random@0.3.0";
import * as logging from "pumpkin:plugin/logging@0.2.1";
import { executeAction } from "./actions.js";
import {
  adapterID, adapterSchema, schema, playerActions, sessionActions,
  uuidPattern, Failure, validateEnvelope,
} from "./protocol.js";

const serverVersion = "0.3.1+26.4.1-26.70";
const messageLimit = 1 << 20;
const journalLimit = 64 << 20;
const read = { read: true };
const write = { write: true };
const directory = { read: true, mutateDirectory: true };

function uuid() {
  const b = getRandomBytes(16n);
  if (b.length !== 16) throw new Error("Incomplete random UUID");
  b[6] = (b[6] & 15) | 64;
  b[8] = (b[8] & 63) | 128;
  const s = Array.from(b, x => x.toString(16).padStart(2, "0")).join("");
  return s.slice(0, 8) + "-" + s.slice(8, 12) + "-" + s.slice(12, 16) + "-" + s.slice(16, 20) + "-" + s.slice(20);
}
function encode(s) {
  const escaped = encodeURIComponent(s);
  const bytes = [];
  for (let i = 0; i < escaped.length; i++) {
    if (escaped[i] === "%") { bytes.push(parseInt(escaped.slice(i + 1, i + 3), 16)); i += 2; }
    else bytes.push(escaped.charCodeAt(i));
  }
  return new Uint8Array(bytes);
}
function decode(bytes) {
  let s = "";
  for (const b of bytes) s += "%" + b.toString(16).padStart(2, "0");
  return decodeURIComponent(s);
}
function dispose(resource) { resource?.[Symbol.dispose]?.(); }
function checked(result) {
  if (result?.tag === "err") throw new Error("WASI filesystem error " + JSON.stringify(result.val));
}
async function entries(dir) {
  const [stream, end] = dir.readDirectory();
  const list = [];
  for await (const item of stream) {
    if (list.length >= 4096) throw new Error("Mailbox directory exceeds 4096 entries");
    list.push(item.name);
  }
  checked(await end.read());
  return list;
}
async function ensureDir(dir, name) {
  if (!(await entries(dir)).includes(name)) await dir.createDirectoryAt(name);
  return await dir.openAt({}, name, { directory: true }, directory);
}
async function writeFile(dir, name, bytes) {
  if (bytes.length > messageLimit) throw new Error("Message exceeds 1 MiB");
  const tmp = ".golem-" + uuid() + ".tmp";
  const f = await dir.openAt({}, tmp, { create: true, exclusive: true }, write);
  try { checked(await f.writeViaStream(bytes, 0n).read()); }
  finally { dispose(f); }
  await dir.renameAt(tmp, dir, name);
}
async function readFile(dir, name) {
  const f = await dir.openAt({}, name, {}, read);
  try {
    const stat = await f.stat();
    if (stat.type.tag !== "regular-file" || stat.size > BigInt(messageLimit))
      throw new Error("Invalid mailbox file");
    const [stream, end] = f.readViaStream(0n);
    const bytes = [];
    for await (const chunk of stream) {
      for (const b of chunk) {
        if (bytes.length >= messageLimit) throw new Error("Message exceeds 1 MiB");
        bytes.push(b);
      }
    }
    checked(await end.read());
    return JSON.parse(decode(bytes));
  } finally { dispose(f); }
}

class PumpkinAgent extends Plugin {
  metadata() {
    return { name: "GolemAgent", version: "0.1.0", authors: ["Bedrock Engineering Suite"],
      description: "Local Golem development mailbox", dependencies: [],
      permissions: ["fs.read.data", "fs.write.data"] };
  }
  async onLoad(ctx) {
    const server = ctx.getServer();
    try {
      if (server.getSysInfo().pumpkinVersion !== serverVersion)
        throw new Error("Unsupported Pumpkin version");
      const dirs = getDirectories();
      const data = dirs.find(([, name]) => name === "data");
      if (!data) throw new Error("Private plugin data permission is required");
      this.root = await ensureDir(data[0], "mailbox");
      for (const [dir] of dirs) dispose(dir);
      this.requests = await ensureDir(this.root, "requests");
      this.responses = await ensureDir(this.root, "responses");
      const lock = await this.root.openAt({}, "agent.lock", { create: true, exclusive: true }, write);
      dispose(lock);
      this.locked = true;
      this.boot = uuid();
      this.start = monotonicNow();
      this.sequence = 0;
      this.eventSequence = 0;
      this.events = [];
      this.subscriptions = new Set();
      this.pending = Promise.resolve();
      this.tick = server.getTickInfo().tickCount;
      await this.record("ready", { server_version: serverVersion });
      const hooks = [
        ["player-join", "PlayerJoinEvent", e => e.getPlayerJoin()],
        ["player-leave", "PlayerQuitEvent", e => e.getPlayerLeave()],
        ["player-chat", "PlayerChatEvent", e => e.getPlayerChat()],
        ["player-teleport", "PlayerTeleportEvent", e => e.getPlayerTeleport()],
      ];
      for (const [type, name, extract] of hooks) {
        this.registerEvent(ctx, type, async (_server, event) => {
          if (!this.subscriptions.has(name)) return;
          const data = extract(event);
          try {
            const observation = { sequence: ++this.eventSequence, class: name,
              player: data.player.getName(), cancelled: !!data.cancelled };
            this.events.push(observation);
            if (this.events.length > 4096) this.events.shift();
            await this.record("event", observation);
          } finally { dispose(data.player); }
        }, "lowest", false);
      }
      this.scheduleRepeatingTask(1, 1, async srv => {
        if (this.busy || this.stopping) return;
        this.busy = true;
        try { this.tick = srv.getTickInfo().tickCount; await this.pump(srv); }
        catch (e) { this.stopping = true; logging.log("error", "GolemAgent stopped: " + String(e)); }
        finally { this.busy = false; }
      });
      await writeFile(this.root, "ready.json", encode(JSON.stringify({
        schema, boot: this.boot, runtime: "pumpkin-local/0.1.0",
        adapter: { schema: adapterSchema, id: adapterID, version: "0.1.0",
          server: { name: "Pumpkin", version: serverVersion },
          capabilities: { player_actions: playerActions, session_actions: sessionActions, events: true } },
      })));
    } catch (e) {
      await this.onUnload();
      throw e;
    } finally { dispose(server); }
  }
  async onUnload() {
    this.stopping = true;
    await this.pending;
    if (this.locked) {
      try { await this.root.unlinkFileAt("ready.json"); } catch (_) {}
      await this.root.unlinkFileAt("agent.lock");
    }
    dispose(this.requests); dispose(this.responses); dispose(this.root);
  }
  record(kind, data) {
    const task = this.pending.then(async () => {
      const row = { schema, adapter_schema: adapterSchema, adapter_id: adapterID,
        boot: this.boot, sequence: ++this.sequence, time: new Date().toISOString(),
        elapsed_nano: String(monotonicNow() - this.start), tick: this.tick, kind, data };
      const bytes = encode(JSON.stringify(row) + "\n");
      const f = await this.root.openAt({}, "journal-" + this.boot + ".jsonl", { create: true }, write);
      try {
        if ((await f.stat()).size + BigInt(bytes.length) > BigInt(journalLimit))
          throw new Error("Journal reached 64 MiB");
        checked(await f.appendViaStream(bytes).read());
      } finally { dispose(f); }
    });
    this.pending = task.catch(e => { this.stopping = true; logging.log("error", String(e)); });
    return task;
  }
  async pump(server) {
    const names = await entries(this.requests);
    const name = names.filter(n => n.endsWith(".json") && uuidPattern.test(n.slice(0, -5))).sort()[0];
    if (!name) return;
    const id = name.slice(0, -5);
    if (names.includes(name + ".claimed") || (await entries(this.responses)).includes(name))
      throw new Error("Duplicate transport ID");
    await this.requests.renameAt(name, this.requests, name + ".claimed");
    let msg;
    try { msg = await readFile(this.requests, name + ".claimed"); }
    catch (e) { await this.record("request.rejected", { id, reason: String(e) }); return; }
    await this.record("request", msg);
    const response = { schema: adapterSchema, adapter_id: adapterID, boot: this.boot,
      transport_id: id, id: msg?.request?.id ?? "", tick: this.tick };
    try {
      validateEnvelope(msg, id, this.boot, Date.now());
      if (names.includes(id + ".cancel")) throw new Failure("cancelled", "Request cancelled");
      response.result = await executeAction(this, server, msg.request);
      response.ok = true;
    } catch (e) {
      const message = String(e.message ?? e);
      response.ok = false; response.error = message;
      response.failure = { code: e instanceof Failure ? e.code : "internal_error", message };
    }
    await this.record("response", response);
    await writeFile(this.responses, name, encode(JSON.stringify(response)));
  }

}
registerPlugin(new PumpkinAgent());
export * from "@pumpkinmc/pumpkin-api-ts";
