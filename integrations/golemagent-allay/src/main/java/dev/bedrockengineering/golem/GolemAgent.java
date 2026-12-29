package dev.bedrockengineering.golem;

import com.google.gson.JsonObject;
import java.io.IOException;
import java.util.*;
import java.util.concurrent.*;
import java.util.function.Supplier;
import org.allaymc.api.entity.Entity;
import org.allaymc.api.entity.EntityInitInfo;
import org.allaymc.api.entity.interfaces.EntityPlayer;
import org.allaymc.api.entity.type.EntityTypes;
import org.allaymc.api.eventbus.event.entity.*;
import org.allaymc.api.math.location.Location3d;
import org.allaymc.api.player.Skin;
import org.allaymc.api.plugin.Plugin;
import org.allaymc.api.server.Server;
import org.allaymc.server.utils.GitProperties;
import org.allaymc.server.world.AllayDimension;
import static dev.bedrockengineering.golem.Mailbox.*;

/** Local, controller-free player entities. No client login is simulated. */
public final class GolemAgent extends Plugin implements Mailbox.Host {
    private static final String REVISION = "54744934c6be419cdb379778ad7fd231ef9a0f2d";
    private static final List<String> PLAYER = List.of("state", "position", "isAlive", "teleport", "health", "quit");
    private static final List<String> SESSION = List.of("capabilities", "spawn", "list", "reset", "subscribe", "events");
    private static final Set<Class<?>> EVENTS = Set.of(EntitySpawnEvent.class, EntityDespawnEvent.class, EntityTeleportEvent.class);
    private final Map<String, EntityPlayer> players = new TreeMap<>();
    private final Map<Entity, String> tracked = new ConcurrentHashMap<>();
    private final Set<Class<?>> subscriptions = new HashSet<>();
    private final List<Map<String, Object>> events = new ArrayList<>();
    private volatile Mailbox mailbox;
    private long sequence;

    @Override public void onEnable() {
        try {
            Properties stamp = new Properties();
            try (var in = Server.class.getClassLoader().getResourceAsStream("git.properties")) {
                if (in == null) throw new IOException("Missing server revision");
                stamp.load(in);
            }
            if (!REVISION.equals(stamp.getProperty("git.commit.id")) || !"false".equals(stamp.getProperty("git.dirty")))
                throw new IOException("Unsupported Allay revision");
            var bus = Server.getInstance().getEventBus();
            bus.registerListenerFor(EntitySpawnEvent.class, this::observe);
            bus.registerListenerFor(EntityDespawnEvent.class, this::observe);
            bus.registerListenerFor(EntityTeleportEvent.class, this::observe);
            mailbox = new Mailbox(this, getPluginContainer().dataFolder().resolve("mailbox"), "allay");
            mailbox.start("allay-local/0.1.0", Map.of("name", "Allay", "version", GitProperties.getBuildVersion()),
                PLAYER, SESSION, REVISION);
            Server.getInstance().getScheduler().scheduleRepeating(this, () -> {
                var active = mailbox;
                if (active != null) active.pump();
            }, 1);
        } catch (Exception failure) { fatal(failure); }
    }

    @Override public void onDisable() {
        for (var p : List.copyOf(players.values())) {
            try { p.remove(); } catch (RuntimeException ignored) { }
        }
        players.clear();
        tracked.clear();
        closeMailbox();
    }

    private synchronized void observe(EntityEvent event) {
        String name = tracked.get(event.getEntity());
        if (name == null || mailbox == null || !subscriptions.contains(event.getClass())) return;
        var row = new LinkedHashMap<String, Object>();
        row.put("sequence", ++sequence);
        row.put("class", event.getClass().getName());
        row.put("tick", tick());
        row.put("player", name);
        row.put("cancelled", event instanceof org.allaymc.api.eventbus.event.CancellableEvent c && c.isCancelled());
        events.add(row);
        if (events.size() > 4096) events.remove(0);
        try { mailbox.record("event", row); } catch (IOException failure) { fatal(failure); }
    }

    @Override public long tick() { return Server.getInstance().getTick(); }
    @Override public void fatal(Exception failure) {
        System.err.println("Golem Allay mailbox stopped: " + failure);
        closeMailbox();
    }
    private synchronized void closeMailbox() {
        if (mailbox != null) {
            try { mailbox.close(); } catch (IOException failure) { System.err.println(failure); }
            mailbox = null;
        }
    }

    @Override public Object execute(JsonObject request) {
        String op = string(request, "op", "");
        if (request.has("args") && !request.get("args").isJsonObject()) throw new IllegalArgumentException("args must be an object");
        JsonObject args = request.has("args") ? request.getAsJsonObject("args") : new JsonObject();
        Set<String> allowed = switch (op) {
            case "spawn" -> Set.of("name");
            case "teleport" -> Set.of("x", "y", "z");
            case "health" -> Set.of("value");
            case "subscribe" -> Set.of("class");
            case "events" -> Set.of("after");
            case "capabilities", "list", "reset", "state", "position", "isAlive", "quit" -> Set.of();
            default -> throw new Failure("unsupported_action", "Unsupported adapter action");
        };
        for (String key : args.keySet()) if (!allowed.contains(key)) throw new IllegalArgumentException("Unknown argument " + key);
        switch (op) {
            case "capabilities": return Map.of("runtime", "allay-local/0.1.0", "evidence", "server_side_simulation",
                "action_schema", "urn:bedrock-engineering-suite:golem:actions:1", "player_actions", PLAYER,
                "session_actions", SESSION, "limitations", List.of("Controller-free player entities; no login, chat or rendering"));
            case "list": return new ArrayList<>(players.keySet());
            case "reset": for (String name : List.copyOf(players.keySet())) remove(name); return Map.of("reset", true);
            case "spawn": {
                String name = string(args, "name", "");
                if (!name.matches("[A-Za-z][A-Za-z0-9_]{0,15}") ||
                    players.keySet().stream().anyMatch(n -> n.equalsIgnoreCase(name)))
                    throw new IllegalArgumentException("Invalid or duplicate simulation name");
                if (players.size() >= 32) throw new Failure("resource_limit", "32-player limit reached");
                var loc = Server.getInstance().getWorldPool().getGlobalSpawnPoint();
                var dimension = loc.dimension();
                var p = EntityTypes.PLAYER.createEntity(EntityInitInfo.builder().dimension(dimension).build());
                p.setLocationBeforeSpawn(new Location3d(loc));
                p.setDisplayName(name); p.setNameTag(name); p.setNameTagAlwaysShow(true);
                p.setSkin(Skin.builder().skinId("GolemLocal").playFabId("")
                    .skinResourcePatch("{\"geometry\":{\"default\":\"geometry.humanoid.custom\"}}")
                    .skinData(new Skin.ImageData(64, 64, new byte[64 * 64 * 4]))
                    .capeData(Skin.ImageData.EMPTY).animations(List.of()).skinGeometry("")
                    .animationData("").geometryDataEngineVersion("").capeId("").fullId("GolemLocal")
                    .skinColor("#000000").armSize("wide").personaPieces(List.of())
                    .pieceTintColors(List.of()).profileHash("").build());
                tracked.put(p, name);
                var added = new CompletableFuture<Boolean>();
                dimension.getEntityManager().addEntity(p, () -> added.complete(p.isSpawned()));
                try {
                    if (!await(added)) throw new IllegalStateException("Entity insertion failed");
                } catch (RuntimeException failure) {
                    p.remove(); tracked.remove(p); throw failure;
                }
                players.put(name, p);
                return state(name, p);
            }
            case "subscribe": {
                String name = string(args, "class", "");
                Class<?> type = EVENTS.stream().filter(c -> c.getName().equals(name)).findFirst()
                    .orElseThrow(() -> new IllegalArgumentException("Unsupported event class"));
                synchronized (this) { subscriptions.add(type); return Map.of("class", name, "after", sequence); }
            }
            case "events": {
                long after = args.has("after") ? args.get("after").getAsLong() : 0;
                synchronized (this) {
                    if (after < 0 || (!events.isEmpty() && after < (long)events.get(0).get("sequence") - 1))
                        throw new IllegalArgumentException("Event cursor expired or invalid");
                    return Map.of("next", sequence, "events", events.stream().filter(e -> (long)e.get("sequence") > after).toList());
                }
            }
            default: break;
        }
        String name = string(request, "player", "");
        EntityPlayer p = players.get(name);
        if (p == null || !p.isSpawned()) throw new IllegalArgumentException("Unknown simulated player entity");
        return switch (op) {
            case "state" -> state(name, p);
            case "position" -> position(p);
            case "isAlive" -> p.isAlive();
            case "teleport" -> {
                var target = new Location3d(number(args, "x"), number(args, "y"), number(args, "z"), p.getLocation().dimension());
                yield Map.of("success", inDimension(p, () -> p.teleport(target)));
            }
            case "health" -> {
                if (args.has("value")) {
                    double value = number(args, "value");
                    if (value < 0 || value > p.getMaxHealth()) throw new IllegalArgumentException("Health outside player range");
                    inDimension(p, () -> { p.setHealth((float)value); return true; });
                }
                yield p.getHealth();
            }
            case "quit" -> { remove(name); yield Map.of("closed", true); }
            default -> throw new Failure("unsupported_action", "Unsupported adapter action");
        };
    }

    private void remove(String name) {
        var p = players.get(name);
        if (p == null) return;
        var done = new CompletableFuture<Boolean>();
        p.remove(() -> done.complete(true));
        await(done);
        players.remove(name);
        tracked.remove(p);
    }
    private static <T> T inDimension(Entity p, Supplier<T> operation) {
        var result = new CompletableFuture<T>();
        ((AllayDimension)p.getLocation().dimension()).getMailbox().execute(() -> {
            if (result.isCancelled()) return;
            try { result.complete(operation.get()); } catch (Throwable failure) { result.completeExceptionally(failure); }
        });
        return await(result);
    }
    private static <T> T await(CompletableFuture<T> result) {
        try { return result.get(10, TimeUnit.SECONDS); }
        catch (InterruptedException failure) {
            result.cancel(false); Thread.currentThread().interrupt();
            throw new IllegalStateException("Dimension operation interrupted", failure);
        }
        catch (ExecutionException | TimeoutException failure) {
            result.cancel(false); throw new IllegalStateException("Dimension operation failed", failure);
        }
    }
    private static Map<String, Object> position(EntityPlayer p) {
        var v = p.getLocation(); return Map.of("x", v.x(), "y", v.y(), "z", v.z());
    }
    private static Map<String, Object> state(String name, EntityPlayer p) {
        return Map.of("name", name, "online", false, "spawned", p.isSpawned(), "alive", p.isAlive(),
            "position", position(p), "world", p.getWorld().getName(), "health", p.getHealth());
    }
}
