package dev.bedrockengineering.golem;

import com.google.gson.*;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.*;
import java.nio.file.attribute.*;
import java.time.Instant;
import java.util.*;

/** The local Golem v2 mailbox shared by the Java server adapters. */
final class Mailbox {
    interface Host {
        long tick();
        Object execute(JsonObject request);
        void fatal(Exception failure);
    }

    private static final String SCHEMA = "bedrockdebugproxy.golem.v1";
    private static final String ADAPTER = "bedrockdebugproxy.golem.v2";
    private static final int LIMIT = 1 << 20;
    private final Gson gson = new GsonBuilder().disableHtmlEscaping().create();
    private final Host host;
    private final Path root;
    private final String id;
    private Path journal;
    private String boot;
    private long started, sequence;

    Mailbox(Host host, Path root, String id) {
        this.host = host;
        this.root = root.toAbsolutePath().normalize();
        this.id = id;
    }

    void start(String runtime, Map<String, String> server, List<String> players, List<String> sessions, String revision) throws IOException {
        privateDirectory(root);
        for (String name : List.of("requests", "responses")) privateDirectory(root.resolve(name));
        boot = UUID.randomUUID().toString();
        started = System.nanoTime();
        journal = root.resolve("journal-" + boot + ".jsonl");
        Map<String, Object> adapter = Map.of("schema", ADAPTER, "id", id, "version", "0.1.0", "server", server,
            "capabilities", Map.of("player_actions", players, "session_actions", sessions, "events", true));
        record("ready", Map.of("server_revision", revision));
        write(root.resolve("ready.json"), Map.of("schema", SCHEMA, "boot", boot, "runtime", runtime, "adapter", adapter));
    }

    void close() throws IOException { Files.deleteIfExists(root.resolve("ready.json")); }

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

    synchronized void record(String kind, Object data) throws IOException {
        var row = new LinkedHashMap<String, Object>();
        row.put("schema", SCHEMA); row.put("adapter_schema", ADAPTER); row.put("adapter_id", id);
        row.put("boot", boot); row.put("sequence", ++sequence); row.put("time", Instant.now().toString());
        row.put("elapsed_nano", Long.toString(System.nanoTime() - started)); row.put("tick", host.tick());
        row.put("kind", kind); row.put("data", data);
        byte[] bytes = (gson.toJson(row) + "\n").getBytes(StandardCharsets.UTF_8);
        if (Files.exists(journal) && Files.size(journal) + bytes.length > 64L * LIMIT)
            throw new IOException("Golem journal reached its 64 MiB limit");
        Files.write(journal, bytes, StandardOpenOption.CREATE, StandardOpenOption.APPEND);
    }

    void pump() {
        try (var files = Files.list(root.resolve("requests"))) {
            var next = files.filter(p -> p.getFileName().toString().endsWith(".json")).sorted().findFirst();
            if (next.isEmpty()) return;
            Path request = next.get();
            String transport = request.getFileName().toString().replaceFirst("\\.json$", "");
            Path claimed = request.resolveSibling(request.getFileName() + ".claimed");
            if (Files.exists(claimed, LinkOption.NOFOLLOW_LINKS) ||
                Files.exists(root.resolve("responses").resolve(transport + ".json"), LinkOption.NOFOLLOW_LINKS)) {
                Files.move(request, request.resolveSibling(request.getFileName() + "." + UUID.randomUUID() + ".duplicate"));
                record("request.rejected", Map.of("reason", "duplicate", "id", transport));
                return;
            }
            Files.move(request, claimed);
            if (!transport.matches("[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}") ||
                !Files.isRegularFile(claimed, LinkOption.NOFOLLOW_LINKS) || Files.size(claimed) > LIMIT) {
                record("request.rejected", Map.of("reason", "invalid_file", "id", transport)); return;
            }
            JsonObject envelope;
            try { envelope = JsonParser.parseString(Files.readString(claimed)).getAsJsonObject(); }
            catch (RuntimeException e) { record("request.rejected", Map.of("reason", "invalid_json", "id", transport)); return; }
            if (!isString(envelope, "transport_id") || !transport.equals(envelope.get("transport_id").getAsString())) {
                record("request.rejected", Map.of("reason", "identity_mismatch", "id", transport)); return;
            }
            JsonObject action = envelope.has("request") && envelope.get("request").isJsonObject()
                ? envelope.getAsJsonObject("request") : new JsonObject();
            if (!isString(action, "id") || !isString(action, "op")) {
                record("request.rejected", Map.of("reason", "invalid_request", "id", transport)); return;
            }
            var response = new LinkedHashMap<String, Object>();
            response.put("schema", ADAPTER); response.put("adapter_id", id); response.put("boot", boot);
            response.put("transport_id", transport); response.put("id", string(action, "id", ""));
            response.put("tick", host.tick());
            record("request", envelope);
            try {
                if (!ADAPTER.equals(string(envelope, "schema", "")) || !id.equals(string(envelope, "adapter_id", "")) ||
                    !boot.equals(string(envelope, "boot", ""))) throw new Failure("identity_mismatch", "Request belongs to another boot or adapter");
                long deadline = envelope.has("deadline_unix_ms") ? envelope.get("deadline_unix_ms").getAsLong() : 0;
                if (deadline <= System.currentTimeMillis()) throw new Failure("deadline_exceeded", "Request deadline expired");
                if (deadline > System.currentTimeMillis() + 600000) throw new IllegalArgumentException("Deadline exceeds ten minutes");
                if (Files.exists(root.resolve("requests").resolve(transport + ".cancel"))) throw new Failure("cancelled", "Request cancelled");
                response.put("result", host.execute(action)); response.put("ok", true);
            } catch (RuntimeException e) {
                String code = e instanceof Failure f ? f.code : e instanceof IllegalArgumentException ? "invalid_argument" : "internal_error";
                String message = e.getMessage() == null ? e.getClass().getSimpleName() : e.getMessage();
                response.put("ok", false); response.put("error", message);
                response.put("failure", Map.of("code", code, "message", message));
            }
            record("response", response);
            write(root.resolve("responses").resolve(transport + ".json"), response);
        } catch (Exception e) { host.fatal(e); }
    }

    static String string(JsonObject obj, String key, String fallback) {
        if (!obj.has(key)) return fallback;
        if (!isString(obj, key)) throw new IllegalArgumentException(key + " must be a bounded string");
        return obj.get(key).getAsString();
    }
    private static boolean isString(JsonObject obj, String key) {
        return obj.has(key) && obj.get(key).isJsonPrimitive() && obj.getAsJsonPrimitive(key).isString()
            && obj.get(key).getAsString().length() <= 32768;
    }
    static double number(JsonObject obj, String key) {
        if (!obj.has(key) || !obj.get(key).isJsonPrimitive() || !obj.getAsJsonPrimitive(key).isNumber())
            throw new IllegalArgumentException(key + " must be numeric");
        double value = obj.get(key).getAsDouble();
        if (!Double.isFinite(value) || Math.abs(value) > 30000000) throw new IllegalArgumentException(key + " outside range");
        return value;
    }
    static final class Failure extends RuntimeException {
        final String code;
        Failure(String code, String message) { super(message); this.code = code; }
    }
}
