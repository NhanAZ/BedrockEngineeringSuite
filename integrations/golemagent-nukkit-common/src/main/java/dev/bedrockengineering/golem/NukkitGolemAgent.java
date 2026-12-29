package dev.bedrockengineering.golem;

import com.google.gson.JsonObject;
import java.io.IOException;
import java.util.*;
import cn.nukkit.Player;
import cn.nukkit.Nukkit;
import cn.nukkit.event.*;
import cn.nukkit.event.player.*;
import cn.nukkit.math.Vector3;
import cn.nukkit.plugin.PluginBase;
import static dev.bedrockengineering.golem.Mailbox.*;

/** Shared local Golem actions for the pinned Nukkit family APIs. */
abstract class NukkitGolemAgent extends PluginBase implements Listener, Mailbox.Host {
    private final String revision, adapterId, runtime;
    NukkitGolemAgent(String revision, String adapterId, String runtime) {
        this.revision = revision; this.adapterId = adapterId; this.runtime = runtime;
    }
    private static final List<String> PLAYER = List.of("state", "position", "isOnline", "isAlive", "teleport", "chat", "health", "quit");
    private static final List<String> SESSION = List.of("capabilities", "spawn", "list", "reset", "subscribe", "events");
    private static final Map<String, Class<? extends Event>> EVENTS = Map.of(
        "PlayerJoinEvent", PlayerJoinEvent.class, "PlayerQuitEvent", PlayerQuitEvent.class,
        "PlayerChatEvent", PlayerChatEvent.class, "PlayerTeleportEvent", PlayerTeleportEvent.class);
    private final Map<String, SyntheticPlayer> players = new TreeMap<>();
    private final Set<String> subscriptions = new HashSet<>();
    private final List<Map<String, Object>> events = new ArrayList<>();
    private Mailbox mailbox;
    private long eventSequence;
    private int nextPort = 40000;

    @Override public void onEnable() {
        try {
            String actualRevision = Nukkit.GIT_INFO == null ? "unknown" : Nukkit.GIT_INFO.getProperty("git.commit.id", "unknown");
            if (!revision.equals(actualRevision)) throw new IOException("Unsupported Nukkit revision " + actualRevision);
            mailbox = new Mailbox(this, getDataFolder().toPath().resolve("mailbox"), adapterId);
            mailbox.start(runtime, Map.of("name", getServer().getName(), "version", getServer().getNukkitVersion()),
                PLAYER, SESSION, revision);
            getServer().getScheduler().scheduleRepeatingTask(this, mailbox::pump, 1);
        } catch (Exception e) { fatal(e); }
    }

    @Override public void onDisable() {
        if (mailbox != null) {
            try { mailbox.close(); } catch (IOException e) { getLogger().error("Cannot remove readiness", e); }
        }
        reset();
    }

    @Override public long tick() { return getServer().getTick(); }
    @Override public void fatal(Exception failure) {
        getLogger().error("Golem mailbox stopped", failure);
        getServer().getPluginManager().disablePlugin(this);
    }
    @Override public Object execute(JsonObject request) {
        String op = string(request, "op", "");
        if (request.has("args") && !request.get("args").isJsonObject()) throw new IllegalArgumentException("args must be an object");
        JsonObject args = request.has("args") && request.get("args").isJsonObject()
            ? request.getAsJsonObject("args") : new JsonObject();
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
            case "capabilities": return Map.of("runtime", runtime, "evidence", "server_side_simulation",
                "action_schema", "urn:bedrock-engineering-suite:golem:actions:1", "player_actions", PLAYER, "session_actions", SESSION,
                "limitations", List.of("No network login or rendering", "Only advertised actions are available", "No trusted script execution"));
            case "list": return new ArrayList<>(players.keySet());
            case "reset": reset(); return Map.of("reset", true);
            case "spawn": {
                String name = string(args, "name", "");
                if (!name.matches("[A-Za-z][A-Za-z0-9_]{0,15}")) throw new IllegalArgumentException("Invalid simulation name");
                if (players.size() >= 32) throw new Failure("resource_limit", "32-player limit reached");
                if (players.keySet().stream().anyMatch(n -> n.equalsIgnoreCase(name)) ||
                    getServer().getOnlinePlayers().values().stream().anyMatch(p -> p.getName().equalsIgnoreCase(name)) ||
                    getServer().isOp(name)) throw new IllegalArgumentException("Name is already in use or is an operator");
                SyntheticPlayer p = SyntheticPlayer.spawn(getServer(), name, nextPort);
                nextPort = 40000 + (nextPort - 40000 + 1) % 20000;
                players.put(name, p); return state(p);
            }
            case "subscribe": return subscribe(string(args, "class", ""));
            case "events": return eventView(args.has("after") ? args.get("after").getAsLong() : 0);
            default: break;
        }
        String name = string(request, "player", "");
        SyntheticPlayer p = players.get(name);
        if (p == null || !p.isConnected()) throw new IllegalArgumentException("Unknown simulated player");
        return switch (op) {
            case "state" -> state(p);
            case "position" -> position(p);
            case "isOnline" -> p.isOnline();
            case "isAlive" -> p.isAlive();
            case "teleport" -> Map.of("success", p.teleport(new Vector3(number(args, "x"), number(args, "y"), number(args, "z"))));
            case "chat" -> Map.of("success", p.chat(string(args, "message", "")));
            case "health" -> {
                if (args.has("value")) {
                    double value = number(args, "value");
                    if (value < 0 || value > p.getMaxHealth()) throw new IllegalArgumentException("Health outside player range");
                    p.setHealth((float)value);
                }
                yield p.getHealth();
            }
            case "quit" -> {
                p.close("", string(args, "reason", "Simulation ended"), false); players.remove(name); yield Map.of("closed", true);
            }
            default -> throw new Failure("unsupported_action", "Unsupported adapter action");
        };
    }

    private Object subscribe(String name) {
        Class<? extends Event> type = EVENTS.get(name.substring(name.lastIndexOf('.') + 1));
        if (type == null || !type.getName().equals(name)) throw new IllegalArgumentException("Unsupported event class");
        if (subscriptions.add(name)) {
            getServer().getPluginManager().registerEvent(type, this, EventPriority.MONITOR,
                (listener, event) -> observe(event), this, false);
        }
        return Map.of("class", name, "after", eventSequence);
    }

    private synchronized void observe(Event event) {
        var data = new LinkedHashMap<String, Object>();
        data.put("sequence", ++eventSequence); data.put("class", event.getClass().getName());
        data.put("tick", getServer().getTick());
        data.put("cancelled", event instanceof Cancellable c && c.isCancelled());
        events.add(data);
        if (events.size() > 4096) events.remove(0);
        try { mailbox.record("event", data); }
        catch (IOException e) {
            getLogger().error("Cannot journal event", e);
            getServer().getScheduler().scheduleTask(this, () -> getServer().getPluginManager().disablePlugin(this));
        }
    }

    private synchronized Object eventView(long after) {
        if (after < 0 || (!events.isEmpty() && after < (long)events.get(0).get("sequence") - 1))
            throw new IllegalArgumentException("Event cursor expired or invalid");
        return Map.of("next", eventSequence, "events", events.stream().filter(e -> (long)e.get("sequence") > after).toList());
    }

    private static Map<String, Object> position(Player p) {
        return Map.of("x", p.x, "y", p.y, "z", p.z);
    }
    private static Map<String, Object> state(Player p) {
        return Map.of("name", p.getName(), "online", p.isOnline(), "alive", p.isAlive(),
            "position", position(p), "world", p.getLevel().getName(), "health", p.getHealth());
    }
    private void reset() {
        for (SyntheticPlayer p : List.copyOf(players.values())) if (p.isConnected()) p.close("", "Simulation reset", false);
        players.clear();
    }
}
