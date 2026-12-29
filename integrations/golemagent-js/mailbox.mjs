import * as fs from "node:fs";
import * as path from "node:path";
import { randomUUID } from "node:crypto";
import { schema, adapterSchema, uuidPattern, Failure, validateEnvelope, validateArgs } from "./protocol.mjs";

const limit = 1 << 20, journalLimit = 64 << 20;
const playerActions = ["state", "position", "isOnline", "isAlive", "teleport"];
const sessionActions = ["capabilities", "list", "subscribe", "events"];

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

export function openMailbox({ directory, id, serverName, serverVersion, runtime, tick, eventClasses, execute }) {
  const root = path.resolve(directory);
  privateDirectory(root);
  const requests = path.join(root, "requests"), responses = path.join(root, "responses");
  privateDirectory(requests); privateDirectory(responses);
  const lock = path.join(root, "agent.lock"), ready = path.join(root, "ready.json");
  fs.closeSync(fs.openSync(lock, "wx", 0o600));
  const boot = randomUUID(), start = process.hrtime.bigint();
  let journal, timer, sequence = 0, eventSequence = 0, bytes = 0, stopped = false, busy = false;
  let pending = Promise.resolve(), closing;
  const subscriptions = new Set(), observations = [];
  function record(kind, data) {
    const row = Buffer.from(JSON.stringify({
      schema, adapter_schema: adapterSchema, adapter_id: id, boot,
      sequence: sequence + 1, time: new Date().toISOString(),
      elapsed_nano: String(process.hrtime.bigint() - start), tick: tick(), kind, data,
    }) + "\n");
    if (bytes + row.length > journalLimit) throw new Error("Journal reached 64 MiB");
    fs.writeFileSync(journal, row);
    bytes += row.length; sequence++;
  }
  function stop() {
    stopped = true;
    clearInterval(timer);
    try { fs.unlinkSync(ready); } catch (e) { if (e.code !== "ENOENT") throw e; }
  }
  function emit(className, player, cancelled = false, phase) {
    if (stopped || !subscriptions.has(className)) return;
    try {
      const value = { sequence: ++eventSequence, class: className, player, cancelled, phase };
      record("event", value);
      observations.push(value);
      if (observations.length > 4096) observations.shift();
    } catch (error) { console.error("GolemAgent event failed:", error.message); stop(); }
  }
  async function action(request) {
    const op = request.op, args = request.args ?? {};
    validateArgs(op, args, eventClasses);
    if (op === "capabilities") return { runtime, evidence: "server_side_simulation",
      action_schema: "urn:bedrock-engineering-suite:golem:actions:1",
      player_actions: playerActions, session_actions: sessionActions,
      limitations: ["Existing online players only; no simulated spawn"] };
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
    return await execute(request, args);
  }
  async function pump() {
    const names = [], dir = fs.opendirSync(requests);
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
      id: msg?.request?.id ?? "", tick: tick() };
    try {
      validateEnvelope(msg, transport, boot, Date.now(), id);
      if (names.includes(transport + ".cancel")) throw new Failure("cancelled", "Request cancelled");
      response.result = await action(msg.request);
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
    record("ready", { server_version: serverVersion });
    publish(ready, { schema, boot, runtime, adapter: { schema: adapterSchema, id, version: "0.1.0",
      server: { name: serverName, version: serverVersion },
      capabilities: { player_actions: playerActions, session_actions: sessionActions, events: true } } });
    timer = setInterval(() => {
      if (stopped || busy) return;
      busy = true;
      pending = pump().catch(error => { console.error("GolemAgent stopped:", error.message); stop(); })
        .finally(() => { busy = false; });
    }, 50);
    timer.unref();
  } catch (error) {
    stop();
    if (journal !== undefined) fs.closeSync(journal);
    fs.unlinkSync(lock);
    throw error;
  }
  return { emit, close() {
    if (!closing) closing = (async () => {
      stop(); await pending; fs.closeSync(journal); fs.unlinkSync(lock);
    })();
    return closing;
  } };
}
