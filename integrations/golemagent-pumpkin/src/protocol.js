import { validateEnvelope as envelope, validateArgs as args } from "../../golemagent-js/protocol.mjs";
export { schema, adapterSchema, uuidPattern, Failure } from "../../golemagent-js/protocol.mjs";

export const adapterID = "pumpkin";
export const playerActions = ["state", "position", "isOnline", "isAlive", "teleport"];
export const sessionActions = ["capabilities", "list", "subscribe", "events"];
export const eventClasses = ["PlayerJoinEvent", "PlayerQuitEvent", "PlayerChatEvent", "PlayerTeleportEvent"];
export const validateEnvelope = (msg, id, boot, now) => envelope(msg, id, boot, now, adapterID);
export const validateArgs = (op, value) => args(op, value, eventClasses);
