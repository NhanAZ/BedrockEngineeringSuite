import { openMailbox } from "../golemagent-js/mailbox.mjs";
import { Failure } from "../golemagent-js/protocol.mjs";

const version = "0.30.3";
const eventClasses = ["PlayerJoinEvent", "PlayerQuitEvent", "PlayerChatEvent"];

// The caller owns the server and must close the agent before shutting it down.
export function attachGolemAgent(server, directory) {
  if (server.getVersion() !== version) throw new Error("Unsupported JSPrismarine version");
  const sessions = () => server.getSessionManager().getSessions();
  const mailbox = openMailbox({
    directory, id: "jsprismarine", serverName: "JSPrismarine", serverVersion: version,
    runtime: "jsprismarine-local/0.1.0", tick: () => server.getTick(), eventClasses,
    async execute(request, args) {
      const op = request.op;
      if (op === "list") return sessions().map(s => s.identity.name).sort();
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
    },
  });
  const listeners = [];
  function listen(name, listener) {
    server.on(name, listener);
    listeners.push([name, listener]);
  }
  function detach() {
    for (const [name, listener] of listeners.splice(0)) server.removeListener(name, listener);
  }
  try {
    listen("playerSpawn", e => mailbox.emit("PlayerJoinEvent", e.getIdentity().name, e.isCanceled(), "before_spawn"));
    listen("playerDisconnect", e => mailbox.emit("PlayerQuitEvent", e.getIdentity().name, e.isCanceled(), "before_disconnect"));
    listen("chat", e => {
      const sender = e.getChat().getSender();
      const session = sessions().find(s => s === sender || s.getPlayer() === sender);
      if (session) mailbox.emit("PlayerChatEvent", session.identity.name, e.isCanceled(), "before_delivery");
    });
  } catch (error) {
    detach();
    void mailbox.close();
    throw error;
  }
  return { close() { detach(); return mailbox.close(); } };
}
