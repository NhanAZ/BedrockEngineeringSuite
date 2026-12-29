export const schema = "bedrockdebugproxy.golem.v1";
export const adapterSchema = "bedrockdebugproxy.golem.v2";
export const adapterID = "pumpkin";
export const playerActions = ["state", "position", "isOnline", "isAlive", "teleport"];
export const sessionActions = ["capabilities", "list", "subscribe", "events"];
export const eventClasses = ["PlayerJoinEvent", "PlayerQuitEvent", "PlayerChatEvent", "PlayerTeleportEvent"];
export const uuidPattern = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/;

export class Failure extends Error {
  constructor(code, message) { super(message); this.code = code; }
}
export function validateEnvelope(msg, id, boot, now) {
  if (!msg || msg.schema !== adapterSchema || msg.adapter_id !== adapterID ||
      msg.boot !== boot || msg.transport_id !== id) {
    throw new Failure("identity_mismatch", "Request belongs to another boot or adapter");
  }
  if (!Number.isSafeInteger(msg.deadline_unix_ms) || msg.deadline_unix_ms <= now)
    throw new Failure("deadline_exceeded", "Request deadline expired");
  if (msg.deadline_unix_ms > now + 600000)
    throw new Failure("invalid_argument", "Deadline exceeds ten minutes");
  if (!msg.request || typeof msg.request.id !== "string" || !msg.request.id ||
      msg.request.id.length > 32768 || typeof msg.request.op !== "string")
    throw new Failure("invalid_argument", "Invalid request");
}
export function validateArgs(op, args) {
  const allowed = {
    capabilities: [], list: [], subscribe: ["class"], events: ["after"],
    state: [], position: [], isOnline: [], isAlive: [], teleport: ["x", "y", "z"],
  };
  if (!Object.hasOwn(allowed, op)) throw new Failure("unsupported_action", "Unsupported adapter action");
  if (!args || typeof args !== "object" || Array.isArray(args) ||
      Object.keys(args).some(key => !allowed[op].includes(key)))
    throw new Failure("invalid_argument", "Invalid action arguments");
  if (op === "subscribe" && !eventClasses.includes(args.class))
    throw new Failure("invalid_argument", "Unsupported event class");
  if (op === "events" && args.after !== undefined &&
      (!Number.isSafeInteger(args.after) || args.after < 0))
    throw new Failure("invalid_argument", "Invalid event cursor");
  if (op === "teleport" && ["x", "y", "z"].some(k =>
    typeof args[k] !== "number" || !Number.isFinite(args[k]) || Math.abs(args[k]) > 30000000))
    throw new Failure("invalid_argument", "Invalid coordinates");
}
