package dev.bedrockengineering.golem;

import com.google.gson.*;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.nio.file.attribute.*;
import java.time.Instant;
import java.util.*;
import org.powernukkitx.Player;
import org.powernukkitx.PowerNukkitX;
import org.powernukkitx.event.*;
import org.powernukkitx.event.player.*;
import org.powernukkitx.math.Vector3;
import org.powernukkitx.plugin.PluginBase;

/** Private, local-only development mailbox for the pinned PowerNukkitX API. */
public final class GolemAgent extends PluginBase implements Listener {
    private static final String SCHEMA = "bedrockdebugproxy.golem.v1";
    private static final String ADAPTER = "bedrockdebugproxy.golem.v2";
    private static final String ID = "powernukkitx";
    private static final String REVISION = "64b5204606ac803d2289c6b04a067c99c2fb0868";
    private static final int LIMIT = 1 << 20;
    private static final List<String> PLAYER = List.of("state", "position", "isOnline", "isAlive", "teleport", "chat", "health", "quit");
    private static final List<String> SESSION = List.of("capabilities", "spawn", "list", "reset", "subscribe", "events");
    private static final Map<String, Class<? extends Event>> EVENTS = Map.of(
        "PlayerJoinEvent", PlayerJoinEvent.class, "PlayerQuitEvent", PlayerQuitEvent.class,
        "PlayerChatEvent", PlayerChatEvent.class, "PlayerTeleportEvent", PlayerTeleportEvent.class);
    private final Gson gson = new GsonBuilder().disableHtmlEscaping().create();
    private final Map<String, SyntheticPlayer> players = new TreeMap<>();
    private final Set<String> subscriptions = new HashSet<>();
    private final List<Map<String, Object>> events = new ArrayList<>();
    private Path root, journal;
    private String boot;
    private long started, sequence, eventSequence;
    private int nextPort = 40000;

    @Override public void onEnable() {
        try {
            String revision = PowerNukkitX.GIT_INFO == null ? "unknown" : PowerNukkitX.GIT_INFO.getProperty("git.commit.id", "unknown");
            if (!REVISION.equals(revision)) throw new IOException("Unsupported PowerNukkitX revision " + revision);
            root = getDataFolder().toPath().resolve("mailbox").toAbsolutePath().normalize();
            privateDirectory(root);
            for (String name : List.of("requests", "responses")) privateDirectory(root.resolve(name));
            boot = UUID.randomUUID().toString();
            started = System.nanoTime();
            journal = root.resolve("journal-" + boot + ".jsonl");
            Map<String, Object> adapter = Map.of("schema", ADAPTER, "id", ID, "version", "0.1.0",
                "server", Map.of("name", getServer().getName(), "version", PowerNukkitX.VERSION),
                "capabilities", Map.of("player_actions", PLAYER, "session_actions", SESSION, "events", true));
            record("ready", Map.of("server_revision", revision));
            write(root.resolve("ready.json"), Map.of("schema", SCHEMA, "boot", boot, "runtime", "powernukkitx-local/0.1.0", "adapter", adapter));
            getServer().getScheduler().scheduleRepeatingTask(this, this::pump, 1);
        } catch (Exception e) {
            getLogger().error("Cannot initialize private Golem mailbox", e);
            getServer().getPluginManager().disablePlugin(this);
        }
    }

    @Override public void onDisable() {
        if (root != null) {
            try { Files.deleteIfExists(root.resolve("ready.json")); }
            catch (IOException e) { getLogger().error("Cannot remove readiness", e); }
        }
        reset();
    }

    private static void privateDirectory(Path path) throws IOException {
        if (Files.isSymbolicLink(path)) throw new IOException("Mailbox directory is a symbolic link");
        Files.createDirectories(path);
        var posix = Files.getFileAttributeView(path, PosixFileAttributeView.class, LinkOption.NOFOLLOW_LINKS);
        if (posix != null) {
            posix.setPermissions(PosixFilePermissions.fromString("rwx------"));
            return;
        }
        var acl = Files.getFileAttributeView(path, AclFileAttributeView.class, LinkOption.NOFOLLOW_LINKS);
        if (acl == null) throw new IOException("Cannot establish private mailbox permissions");
        var owner = Files.getOwner(path, LinkOption.NOFOLLOW_LINKS);
        var entry = AclEntry.newBuilder().setType(AclEntryType.ALLOW).setPrincipal(owner)
            .setPermissions(EnumSet.allOf(AclEntryPermission.class))
            .setFlags(AclEntryFlag.FILE_INHERIT, AclEntryFlag.DIRECTORY_INHERIT).build();
        acl.setAcl(List.of(entry));
        for (var actual : acl.getAcl()) {
            if (actual.type() == AclEntryType.ALLOW && !actual.principal().equals(owner))
                throw new IOException("Mailbox ACL grants access to another principal");
        }
    }

    private void write(Path target, Object value) throws IOException {
        byte[] bytes = gson.toJson(value).getBytes(StandardCharsets.UTF_8);
        if (bytes.length > LIMIT) throw new IllegalArgumentException("Response exceeds 1 MiB");
        Path tmp = Files.createTempFile(target.getParent(), ".golem-", ".tmp");
        try {
            Files.write(tmp, bytes);
            Files.move(tmp, target, StandardCopyOption.ATOMIC_MOVE, StandardCopyOption.REPLACE_EXISTING);
        } finally { Files.deleteIfExists(tmp); }
    }

    private synchronized void record(String kind, Object data) throws IOException {
        var row = new LinkedHashMap<String, Object>();
        row.put("schema", SCHEMA); row.put("adapter_schema", ADAPTER); row.put("adapter_id", ID);
        row.put("boot", boot); row.put("sequence", ++sequence); row.put("time", Instant.now().toString());
        row.put("elapsed_nano", Long.toString(System.nanoTime() - started)); row.put("tick", getServer().getTick());
        row.put("kind", kind); row.put("data", data);
        byte[] bytes = (gson.toJson(row) + "\n").getBytes(StandardCharsets.UTF_8);
        if (Files.exists(journal) && Files.size(journal) + bytes.length > 64L * LIMIT)
            throw new IOException("Golem journal reached its 64 MiB limit");
        Files.write(journal, bytes, StandardOpenOption.CREATE, StandardOpenOption.APPEND);
    }

    private void pump() {
        try (var files = Files.list(root.resolve("requests"))) {
            var next = files.filter(p -> p.getFileName().toString().endsWith(".json")).sorted().findFirst();
            if (next.isEmpty()) return;
            Path request = next.get();
            String id = request.getFileName().toString().replaceFirst("\\.json$", "");
            Path claimed = request.resolveSibling(request.getFileName() + ".claimed");
            if (Files.exists(claimed, LinkOption.NOFOLLOW_LINKS) ||
                Files.exists(root.resolve("responses").resolve(id + ".json"), LinkOption.NOFOLLOW_LINKS)) {
                Files.move(request, request.resolveSibling(request.getFileName() + "." + UUID.randomUUID() + ".duplicate"));
                record("request.rejected", Map.of("reason", "duplicate", "id", id));
                return;
            }
            Files.move(request, claimed);
            if (!id.matches("[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}") ||
                !Files.isRegularFile(claimed, LinkOption.NOFOLLOW_LINKS) || Files.size(claimed) > LIMIT) {
                record("request.rejected", Map.of("reason", "invalid_file", "id", id)); return;
            }
            JsonObject envelope;
            try { envelope = JsonParser.parseString(Files.readString(claimed)).getAsJsonObject(); }
            catch (RuntimeException e) { record("request.rejected", Map.of("reason", "invalid_json", "id", id)); return; }
            if (!isString(envelope, "transport_id") || !id.equals(envelope.get("transport_id").getAsString())) {
                record("request.rejected", Map.of("reason", "identity_mismatch", "id", id)); return;
            }
            JsonObject action = envelope.has("request") && envelope.get("request").isJsonObject()
                ? envelope.getAsJsonObject("request") : new JsonObject();
            if (!isString(action, "id") || !isString(action, "op")) {
                record("request.rejected", Map.of("reason", "invalid_request", "id", id)); return;
            }
            var response = new LinkedHashMap<String, Object>();
            response.put("schema", ADAPTER); response.put("adapter_id", ID); response.put("boot", boot);
            response.put("transport_id", id); response.put("id", string(action, "id", ""));
            response.put("tick", getServer().getTick());
            record("request", envelope);
            try {
                if (!ADAPTER.equals(string(envelope, "schema", "")) || !ID.equals(string(envelope, "adapter_id", "")) ||
                    !boot.equals(string(envelope, "boot", ""))) throw new Failure("identity_mismatch", "Request belongs to another boot or adapter");
                long deadline = envelope.has("deadline_unix_ms") ? envelope.get("deadline_unix_ms").getAsLong() : 0;
                if (deadline <= System.currentTimeMillis()) throw new Failure("deadline_exceeded", "Request deadline expired");
                if (deadline > System.currentTimeMillis() + 600000) throw new IllegalArgumentException("Deadline exceeds ten minutes");
                if (Files.exists(root.resolve("requests").resolve(id + ".cancel"))) throw new Failure("cancelled", "Request cancelled");
                response.put("result", execute(action)); response.put("ok", true);
            } catch (RuntimeException e) {
                String code = e instanceof Failure f ? f.code : e instanceof IllegalArgumentException ? "invalid_argument" : "internal_error";
                String message = e.getMessage() == null ? e.getClass().getSimpleName() : e.getMessage();
                response.put("ok", false); response.put("error", message);
                response.put("failure", Map.of("code", code, "message", message));
            }
            record("response", response);
            write(root.resolve("responses").resolve(id + ".json"), response);
        } catch (Exception e) {
            getLogger().error("Golem mailbox stopped after an I/O or journal failure", e);
            getServer().getPluginManager().disablePlugin(this);
        }
    }

    private Object execute(JsonObject request) {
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
        try { record("event", data); }
        catch (IOException e) {
            getLogger().error("Cannot journal event", e);
            getServer().getScheduler().scheduleTask(this, () -> getServer().getPluginManager().disablePlugin(this));
        }
    }

    private synchronized Object eventView(long after) {
        if (after < 0 || (!events.isEmpty() && after < (long)events.getFirst().get("sequence") - 1))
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
    private static String string(JsonObject obj, String key, String fallback) {
        if (!obj.has(key)) return fallback;
        var value = obj.get(key);
        if (!value.isJsonPrimitive() || !value.getAsJsonPrimitive().isString() || value.getAsString().length() > 32768)
            throw new IllegalArgumentException(key + " must be a bounded string");
        return value.getAsString();
    }
    private static boolean isString(JsonObject obj, String key) {
        return obj.has(key) && obj.get(key).isJsonPrimitive() && obj.getAsJsonPrimitive(key).isString()
            && obj.get(key).getAsString().length() <= 32768;
    }
    private static double number(JsonObject obj, String key) {
        if (!obj.has(key) || !obj.get(key).isJsonPrimitive() || !obj.getAsJsonPrimitive(key).isNumber())
            throw new IllegalArgumentException(key + " must be numeric");
        double value = obj.get(key).getAsDouble();
        if (!Double.isFinite(value) || Math.abs(value) > 30000000) throw new IllegalArgumentException(key + " outside range");
        return value;
    }
    private static final class Failure extends RuntimeException {
        final String code;
        Failure(String code, String message) { super(message); this.code = code; }
    }
}
