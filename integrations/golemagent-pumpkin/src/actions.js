import { adapterID, playerActions, sessionActions, Failure, validateArgs } from "./protocol.js";

function dispose(resource) { resource?.[Symbol.dispose]?.(); }

export async function executeAction(agent, server, request) {
  const { op } = request;
  const args = request.args ?? {};
  validateArgs(op, args);
  if (op === "capabilities") return {
    runtime: "pumpkin-local/0.1.0", evidence: "server_side_simulation",
    action_schema: "urn:bedrock-engineering-suite:golem:actions:1", player_actions: playerActions,
    session_actions: sessionActions, limitations: ["Existing online players only; no simulated spawn"],
  };
  if (op === "list") {
    const players = server.getAllPlayers();
    try { return players.map(p => p.getName()).sort(); }
    finally { players.forEach(dispose); }
  }
  if (op === "subscribe") {
    agent.subscriptions.add(args.class);
    return { class: args.class, after: agent.eventSequence };
  }
  if (op === "events") {
    const after = args.after ?? 0;
    if (agent.events.length && after < agent.events[0].sequence - 1)
      throw new Failure("invalid_argument", "Event cursor expired");
    return { next: agent.eventSequence, events: agent.events.filter(e => e.sequence > after) };
  }
  if (typeof request.player !== "string" || !request.player)
    throw new Failure("invalid_argument", "A player name is required");
  const player = server.getPlayerByName(request.player);
  if (!player) throw new Failure("invalid_argument", "Player is not online");
  try {
    if (op === "isOnline") return true;
    if (op === "isAlive") return player.getHealth() > 0;
    if (op === "position" || op === "state") {
      const [x, y, z] = player.getPosition();
      const position = { x, y, z };
      return op === "position" ? position : { name: player.getName(), online: true,
        alive: player.getHealth() > 0, health: player.getHealth(), position };
    }
    if (op === "teleport") {
      const world = player.getWorld();
      try { await player.teleport([args.x, args.y, args.z], undefined, undefined, world); }
      finally { dispose(world); }
      return { success: true };
    }
    throw new Failure("unsupported_action", "Unsupported adapter action");
  } finally { dispose(player); }
}
