import { openMailbox } from "../golemagent-js/mailbox.mjs";
import { Failure } from "../golemagent-js/protocol.mjs";

// Use the host's classes so the plugin and server share the same package instances.
export function createGolemAgentPlugin({ Plugin, Vector3f, coreVersion, directory }) {
  if (coreVersion !== "0.8.21") throw new Error("Unsupported Serenity version");
  const eventClasses = ["PlayerJoinEvent", "PlayerQuitEvent", "PlayerChatEvent"];
  return new class GolemAgent extends Plugin {
    constructor() { super("golem-agent", "0.1.0"); }
    async onStartUp() {
      const server = this.serenity;
      this.mailbox = openMailbox({
        directory, id: "serenity", serverName: "Serenity", serverVersion: coreVersion,
        runtime: "serenity-local/0.1.0", tick: () => Number(server.currentTick), eventClasses,
        async execute(request, args) {
          if (request.op === "list") return server.getPlayers().map(p => p.username).sort();
          if (typeof request.player !== "string" || !request.player)
            throw new Failure("invalid_argument", "A player name is required");
          const player = server.getPlayerByUsername(request.player);
          if (request.op === "isOnline") return !!player;
          if (!player) throw new Failure("invalid_argument", "Player is not registered");
          const { x, y, z } = player.position;
          const position = { x, y, z };
          if (request.op === "position") return position;
          if (request.op === "isAlive") return player.isAlive;
          if (request.op === "state") return { name: player.username, online: true,
            alive: player.isAlive, position };
          if (request.op === "teleport") {
            await player.teleport(new Vector3f(args.x, args.y, args.z));
            return { success: true };
          }
          throw new Failure("unsupported_action", "Unsupported adapter action");
        },
      });
    }
    async onShutDown() { await this.mailbox?.close(); this.mailbox = undefined; }
    onPlayerJoin(e) { this.mailbox?.emit("PlayerJoinEvent", e.player.username, false, "login_in_progress"); }
    onPlayerLeave(e) { this.mailbox?.emit("PlayerQuitEvent", e.player.username, false, "disconnect"); }
    onPlayerChat(e) { this.mailbox?.emit("PlayerChatEvent", e.player.username, false, "before_delivery"); }
  }();
}
