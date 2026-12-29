import * as fs from "node:fs";
import * as path from "node:path";
import { randomUUID } from "node:crypto";
import {
  schema, adapterSchema, uuidPattern, Failure, validateEnvelope, validateArgs,
} from "../golemagent-js/protocol.mjs";

const id = "jsprismarine";
const version = "0.30.3";
const playerActions = ["state", "position", "isOnline", "isAlive", "teleport"];
const sessionActions = ["capabilities", "list", "subscribe", "events"];
const events = ["PlayerJoinEvent", "PlayerQuitEvent", "PlayerChatEvent"];
const limit = 1 << 20;
const journalLimit = 64 << 20;

function privateDirectory(dir) {
  fs.mkdirSync(dir, { recursive: true, mode: 0o700 });
  const stat = fs.lstatSync(dir);
  if (!stat.isDirectory() || stat.isSymbolicLink() ||
      (process.platform !== "win32" && (stat.mode & 0o077)))
    throw new Error("Mailbox must be a private directory");
}
function publish(file, value) {
  const bytes = Buffer.from(JSON.stringify(value));
  if (bytes.length > limit) throw new Error("Message exceeds 1 MiB");
  const tmp = file + "." + randomUUID() + ".tmp";
  fs.writeFileSync(tmp, bytes, { flag: "wx", mode: 0o600 });
  fs.renameSync(tmp, file);
}
function read(file) {
  const stat = fs.lstatSync(file);
  if (!stat.isFile() || stat.isSymbolicLink() || stat.size > limit)
    throw new Error("Invalid mailbox file");
  const bytes = fs.readFileSync(file);
  if (bytes.length > limit) throw new Error("Message exceeds 1 MiB");
  return JSON.parse(bytes.toString("utf8"));
}

// Attach to the host's Server before bootstrap. The caller owns server shutdown.
export function attachGolemAgent(server, directory) {
  if (server.getVersion() !== version) throw new Error("Unsupported JSPrismarine version");
  const root = path.resolve(directory);
  privateDirectory(root);
  const requests = path.join(root, "requests"), responses = path.join(root, "responses");
  privateDirectory(requests); privateDirectory(responses);
  const lock = path.join(root, "agent.lock"), ready = path.join(root, "ready.json");
  fs.closeSync(fs.openSync(lock, "wx", 0o600));
  const boot = randomUUID(), start = process.hrtime.bigint();
  let journal, timer, sequence = 0, eventSequence = 0, bytes = 0, stopped = false, busy = false;
  let pending = Promise.resolve();
  const subscriptions = new Set(), observations = [], listeners = [];
  function record(kind, data) {
    const row = Buffer.from(JSON.stringify({
      schema, adapter_schema: adapterSchema, adapter_id: id, boot,
      sequence: sequence + 1, time: new Date().toISOString(),
      elapsed_nano: String(process.hrtime.bigint() - start), tick: server.getTick(), kind, data,
    }) + "\n");
    if (bytes + row.length > journalLimit) throw new Error("Journal reached 64 MiB");
    fs.writeFileSync(journal, row);
    bytes += row.length; sequence++;
  }
  function stop() {
    stopped = true;
    clearInterval(timer);
    for (const [name, listener] of listeners) server.removeListener(name, listener);
    listeners.length = 0;
    try { fs.unlinkSync(ready); } catch (e) { if (e.code !== "ENOENT") throw e; }
  }
  function event(className, player, cancelled) {
    if (stopped || !subscriptions.has(className)) return;
    const phase = { PlayerJoinEvent: "before_spawn", PlayerQuitEvent: "before_disconnect",
      PlayerChatEvent: "before_delivery" }[className];
    const value = { sequence: ++eventSequence, class: className, player, cancelled, phase };
    record("event", value);
    observations.push(value);
    if (observations.length > 4096) observations.shift();
  }
  function listen(name, callback) {
    const listener = value => {
      try { callback(value); }
      catch (error) { console.error("GolemAgent event failed:", error.message); stop(); }
    };
    server.on(name, listener); listeners.push([name, listener]);
  }
  function sessions() { return server.getSessionManager().getSessions(); }
  async function execute(request) {
    const op = request.op, args = request.args ?? {};
    validateArgs(op, args, events);
    if (op === "capabilities") return { runtime: "jsprismarine-local/0.1.0",
      evidence: "server_side_simulation", action_schema: "urn:bedrock-engineering-suite:golem:actions:1",
      player_actions: playerActions, session_actions: sessionActions,
      limitations: ["Existing online players only; no simulated spawn"] };
    if (op === "list") return sessions().map(s => s.identity.name).sort();
    if (op === "subscribe") {
      subscriptions.add(args.class);
      return { class: args.class, after: eventSequence };
    }
    if (op === "events") {
      const after = args.after ?? 0;
      if (observations.length && after < observations[0].sequence - 1)
        throw new Failure("invalid_argument", "Event cursor expired");
      return { next: eventSequence, events: observations.filter(e => e.sequence > after) };
    }
    if (typeof request.player !== "string" || !request.player)
      throw new Failure("invalid_argument", "A player name is required");
    const session = sessions().find(s => s.identity.name === request.player);
    if (op === "isOnline") return !!session;
    if (!session) throw new Failure("invalid_argument", "Player is not online");
    const player = session.getPlayer(), position = player.getPosition();
    const feet = { x: position.getX(), y: player.getFeetY(), z: position.getZ() };
    if (op === "position") return feet;
    if (op === "isAlive") return player.getHealth() > 0;
    if (op === "state") return { name: session.identity.name, online: true,
      alive: player.getHealth() > 0, health: player.getHealth(), position: feet };
    if (op === "teleport") {
      const eyeHeight = position.getY() - feet.y;
      const destination = position.withX(args.x).withY(args.y + eyeHeight).withZ(args.z);
      await session.setPlayerPosition({ position: destination, type: "teleport" });
      return { success: true };
    }
    throw new Failure("unsupported_action", "Unsupported adapter action");
  }
  async function pump() {
    const names = [];
    const dir = fs.opendirSync(requests);
    try {
      for (let entry; (entry = dir.readSync()) !== null;) {
        if (names.length >= 4096) throw new Error("Request directory exceeds 4096 entries");
        names.push(entry.name);
      }
    } finally { dir.closeSync(); }
    names.sort();
    const name = names.find(n => n.endsWith(".json") && uuidPattern.test(n.slice(0, -5)));
    if (!name) return;
    const transport = name.slice(0, -5), claimed = path.join(requests, name + ".claimed");
    const output = path.join(responses, name);
    if (fs.existsSync(claimed) || fs.existsSync(output)) throw new Error("Duplicate transport ID");
    fs.renameSync(path.join(requests, name), claimed);
    let msg;
    try { msg = read(claimed); }
    catch { record("request.rejected", { transport_id: transport }); return; }
    record("request", msg);
    const response = { schema: adapterSchema, adapter_id: id, boot, transport_id: transport,
      id: msg?.request?.id ?? "", tick: server.getTick() };
    try {
      validateEnvelope(msg, transport, boot, Date.now(), id);
      if (names.includes(transport + ".cancel")) throw new Failure("cancelled", "Request cancelled");
      response.result = await execute(msg.request);
      response.ok = true;
    } catch (error) {
      response.ok = false; response.error = String(error.message ?? error);
      response.failure = { code: error instanceof Failure ? error.code : "internal_error", message: response.error };
    }
    record("response", response);
    publish(output, response);
  }
  try {
    journal = fs.openSync(path.join(root, "journal-" + boot + ".jsonl"), "wx", 0o600);
    record("ready", { server_version: version });
    listen("playerSpawn", e => event("PlayerJoinEvent", e.getIdentity().name, e.isCanceled()));
    listen("playerDisconnect", e => event("PlayerQuitEvent", e.getIdentity().name, e.isCanceled()));
    listen("chat", e => {
      const sender = e.getChat().getSender();
      const session = sessions().find(s => s === sender || s.getPlayer() === sender);
      if (session) event("PlayerChatEvent", session.identity.name, e.isCanceled());
    });
    publish(ready, { schema, boot, runtime: "jsprismarine-local/0.1.0",
      adapter: { schema: adapterSchema, id, version: "0.1.0", server: { name: "JSPrismarine", version },
        capabilities: { player_actions: playerActions, session_actions: sessionActions, events: true } } });
    timer = setInterval(() => {
      if (stopped || busy) return;
      busy = true;
      const work = pump().catch(error => { console.error("GolemAgent stopped:", error.message); stop(); });
      pending = work.finally(() => { busy = false; });
    }, 50);
    timer.unref();
  } catch (error) {
    stop();
    if (journal !== undefined) fs.closeSync(journal);
    fs.unlinkSync(lock);
    throw error;
  }
  let closing;
  return {
    close() {
      if (!closing) closing = (async () => {
        stop(); await pending; fs.closeSync(journal); fs.unlinkSync(lock);
      })();
      return closing;
    },
  };
}
