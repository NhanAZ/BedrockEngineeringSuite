package dev.bedrockengineering.golem;

import com.google.gson.JsonObject;
import java.io.IOException;
import java.nio.file.Path;
import java.util.*;
import org.cloudburstmc.api.event.*;
import org.cloudburstmc.api.event.player.*;
import org.cloudburstmc.api.event.server.ServerLoadEvent;
import org.cloudburstmc.api.event.server.ServerShutdownEvent;
import org.cloudburstmc.api.level.Location;
import org.cloudburstmc.api.plugin.Plugin;
import org.cloudburstmc.server.CloudServer;
import org.cloudburstmc.server.player.CloudPlayer;
import org.cloudburstmc.math.vector.Vector3f;
import static dev.bedrockengineering.golem.Mailbox.*;

@Plugin(id = "golem-agent", name = "GolemAgentCloudburst", version = "0.1.0",
    description = "Private server-local Golem simulation mailbox")
public final class GolemAgent implements Mailbox.Host {
    private static final String REVISION = "1bc9832ab37c1172a9a4faf25c0cfe4fdd962ed9";
    private static final List<String> PLAYER = List.of("state", "position", "isOnline", "isAlive", "teleport", "chat", "health", "quit");
    private static final List<String> SESSION = List.of("capabilities", "spawn", "list", "reset", "subscribe", "events");
    private static final Set<Class<? extends Event>> EVENTS = Set.of(
        PlayerJoinEvent.class, PlayerQuitEvent.class, PlayerChatEvent.class, PlayerTeleportEvent.class);
    private final Map<String, LocalPlayer> players = new TreeMap<>();
    private final Set<Class<?>> subscriptions = new HashSet<>();
    private final List<Map<String, Object>> events = new ArrayList<>();
    private CloudServer server;
    private Mailbox mailbox;
    private long sequence;

    @Listener public void onLoad(ServerLoadEvent event) {
        server = CloudServer.getInstance();
        try {
            Properties stamp = new Properties();
            try (var in = CloudServer.class.getClassLoader().getResourceAsStream("git.properties")) {
                if (in == null) throw new IOException("Missing server revision");
                stamp.load(in);
            }
            if (!REVISION.equals(stamp.getProperty("git.commit.id")) || !"false".equals(stamp.getProperty("git.dirty")))
                throw new IOException("Unsupported Cloudburst revision");
            var plugin = server.getPluginManager().fromInstance(this).orElseThrow();
            Path root = plugin.getDataDirectory().resolve("mailbox");
            mailbox = new Mailbox(this, root, "cloudburst");
            mailbox.start("cloudburst-local/0.1.0", Map.of("name", server.getName(), "version", server.getImplementationVersion()),
                PLAYER, SESSION, REVISION);
            server.getGlobalScheduler().runAtFixedRate(plugin, task -> mailbox.pump(), 1, 1);
        } catch (Exception failure) { fatal(failure); }
    }

    @Listener public void onShutdown(ServerShutdownEvent event) { stop(); }
    @Listener(priority = EventPriority.MONITOR) public void onJoin(PlayerJoinEvent e) { observe(e); }
    @Listener(priority = EventPriority.MONITOR) public void onQuit(PlayerQuitEvent e) { observe(e); }
    @Listener(priority = EventPriority.MONITOR) public void onChat(PlayerChatEvent e) { observe(e); }
    @Listener(priority = EventPriority.MONITOR) public void onTeleport(PlayerTeleportEvent e) { observe(e); }

    private synchronized void observe(Event e) {
        if (!subscriptions.contains(e.getClass()) || mailbox == null) return;
        var row = new LinkedHashMap<String, Object>();
        row.put("sequence", ++sequence); row.put("class", e.getClass().getName()); row.put("tick", tick());
        row.put("cancelled", e instanceof Cancellable c && c.cancellation().isCancelled());
        events.add(row);
        if (events.size() > 4096) events.remove(0);
        try { mailbox.record("event", row); } catch (IOException failure) { fatal(failure); }
    }

    @Override public long tick() { return server.getTick(); }
    @Override public void fatal(Exception failure) {
        System.err.println("Golem Cloudburst mailbox stopped: " + failure);
        if (server != null) server.getPluginManager().fromInstance(this)
            .ifPresent(server.getGlobalScheduler()::cancelTasks);
        stop();
    }
    private void stop() {
        if (mailbox != null) {
            try { mailbox.close(); } catch (IOException failure) { System.err.println(failure); }
            mailbox = null;
        }
        for (LocalPlayer player : List.copyOf(players.values())) player.close();
        players.clear();
    }

    @Override public Object execute(JsonObject request) {
        String op = string(request, "op", "");
        if (request.has("args") && !request.get("args").isJsonObject()) throw new IllegalArgumentException("args must be an object");
        JsonObject args = request.has("args") ? request.getAsJsonObject("args") : new JsonObject();
        Set<String> allowed = switch (op) {
            case "spawn" -> Set.of("name");
            case "teleport" -> Set.of("x", "y", "z");
            case "chat" -> Set.of("message");
            case "health" -> Set.of("value");
            case "quit" -> Set.of("reason");
            case "subscribe" -> Set.of("class");
            case "events" -> Set.of("after");
            case "capabilities", "list", "reset", "state", "position", "isOnline", "isAlive" -> Set.of();
            default -> throw new Failure("unsupported_action", "Unsupported adapter action");
        };
        for (String key : args.keySet()) if (!allowed.contains(key)) throw new IllegalArgumentException("Unknown argument " + key);
        switch (op) {
            case "capabilities": return Map.of("runtime", "cloudburst-local/0.1.0", "evidence", "server_side_simulation",
                "action_schema", "urn:bedrock-engineering-suite:golem:actions:1", "player_actions", PLAYER, "session_actions", SESSION,
                "limitations", List.of("No external network login or rendering", "Only advertised actions are available"));
            case "list": return new ArrayList<>(players.keySet());
            case "reset": stopPlayers(); return Map.of("reset", true);
            case "spawn": {
                String name = string(args, "name", "");
                if (!name.matches("[A-Za-z][A-Za-z0-9_]{0,15}")) throw new IllegalArgumentException("Invalid simulation name");
                if (players.size() >= 32) throw new Failure("resource_limit", "32-player limit reached");
                if (players.keySet().stream().anyMatch(n -> n.equalsIgnoreCase(name)) ||
                    server.getOnlinePlayers().values().stream().anyMatch(p -> p.getName().equalsIgnoreCase(name)))
                    throw new IllegalArgumentException("Name is already in use");
                LocalPlayer local = LocalPlayer.spawn(server, name);
                players.put(name, local); return state(local.player());
            }
            case "subscribe": {
                String name = string(args, "class", "");
                var type = EVENTS.stream().filter(c -> c.getName().equals(name)).findFirst()
                    .orElseThrow(() -> new IllegalArgumentException("Unsupported event class"));
                subscriptions.add(type); return Map.of("class", name, "after", sequence);
            }
            case "events": {
                long after = args.has("after") ? args.get("after").getAsLong() : 0;
                if (after < 0 || (!events.isEmpty() && after < (long)events.get(0).get("sequence") - 1))
                    throw new IllegalArgumentException("Event cursor expired or invalid");
                return Map.of("next", sequence, "events", events.stream().filter(e -> (long)e.get("sequence") > after).toList());
            }
            default: break;
        }
        String name = string(request, "player", "");
        LocalPlayer local = players.get(name);
        if (local == null || !local.player().isConnected()) throw new IllegalArgumentException("Unknown simulated player");
        CloudPlayer p = local.player();
        return switch (op) {
            case "state" -> state(p);
            case "position" -> position(p);
            case "isOnline" -> p.isOnline();
            case "isAlive" -> p.isAlive();
            case "teleport" -> Map.of("success", p.teleport(Vector3f.from((float)number(args, "x"), (float)number(args, "y"), (float)number(args, "z"))));
            case "chat" -> Map.of("success", p.chat(string(args, "message", "")));
            case "health" -> {
                if (args.has("value")) {
                    double value = number(args, "value");
                    if (value < 0 || value > p.getMaxHealth()) throw new IllegalArgumentException("Health outside player range");
                    p.setHealth((float)value);
                }
                yield p.getHealth();
            }
            case "quit" -> { local.close(); players.remove(name); yield Map.of("closed", true); }
            default -> throw new Failure("unsupported_action", "Unsupported adapter action");
        };
    }
    private static Map<String, Object> position(CloudPlayer p) {
        var v = p.getPosition(); return Map.of("x", v.getX(), "y", v.getY(), "z", v.getZ());
    }
    private static Map<String, Object> state(CloudPlayer p) {
        return Map.of("name", p.getName(), "online", p.isOnline(), "alive", p.isAlive(),
            "position", position(p), "world", p.getLevel().getName(), "health", p.getHealth());
    }
    private void stopPlayers() {
        for (LocalPlayer player : List.copyOf(players.values())) player.close();
        players.clear();
    }
}
