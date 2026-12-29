package dev.bedrockengineering.golem;

import com.google.gson.JsonObject;
import java.io.IOException;
import java.util.*;
import org.powernukkitx.Player;
import org.powernukkitx.PowerNukkitX;
import org.powernukkitx.event.*;
import org.powernukkitx.event.player.*;
import org.powernukkitx.math.Vector3;
import org.powernukkitx.plugin.PluginBase;
import static dev.bedrockengineering.golem.Mailbox.*;

/** Private, local-only development mailbox for the pinned PowerNukkitX API. */
public final class GolemAgent extends PluginBase implements Listener, Mailbox.Host {
    private static final String REVISION = "64b5204606ac803d2289c6b04a067c99c2fb0868";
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
            String revision = PowerNukkitX.GIT_INFO == null ? "unknown" : PowerNukkitX.GIT_INFO.getProperty("git.commit.id", "unknown");
            if (!REVISION.equals(revision)) throw new IOException("Unsupported PowerNukkitX revision " + revision);
            mailbox = new Mailbox(this, getDataFolder().toPath().resolve("mailbox"), "powernukkitx");
            mailbox.start("powernukkitx-local/0.1.0", Map.of("name", getServer().getName(), "version", PowerNukkitX.VERSION),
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
            case "capabilities": return Map.of("runtime", "powernukkitx-local/0.1.0", "evidence", "server_side_simulation",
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
                    if (value < 0 || value > p.getHealthMax()) throw new IllegalArgumentException("Health outside player range");
                    p.setHealthCurrent((float)value);
                }
                yield p.getHealthCurrent();
            }
            case "quit" -> {
                p.close(string(args, "reason", "Simulation ended")); players.remove(name); yield Map.of("closed", true);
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
        if (events.size() > 4096) events.removeFirst();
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
            "position", position(p), "world", p.getLevel().getName(), "health", p.getHealthCurrent());
    }
    private void reset() {
        for (SyntheticPlayer p : List.copyOf(players.values())) if (p.isConnected()) p.close("Simulation reset");
        players.clear();
    }
}
