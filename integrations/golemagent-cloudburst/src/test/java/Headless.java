import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import org.cloudburstmc.api.event.server.ServerLoadEvent;
import org.cloudburstmc.api.event.server.ServerLoadType;
import org.cloudburstmc.server.CloudServer;
import org.cloudburstmc.server.configuration.ConfigurationTemplates;
import org.cloudburstmc.server.scheduler.CloudGlobalScheduler;

/** Test-only server launcher. Initializes the real server without binding a listener. */
public final class Headless {
    public static void main(String[] args) throws Exception {
        Path root = Path.of(args[0]).toAbsolutePath();
        Path plugins = Files.createDirectories(root.resolve("plugins"));
        Files.createDirectories(plugins.resolve("bStats"));
        Files.writeString(plugins.resolve("bStats/config.yml"), "enabled: false\n");
        Files.createDirectories(root.resolve("config"));
        String config = ConfigurationTemplates.render("cloudburst-global.yml", "en_US")
            .replace("spark:\n  enabled: true", "spark:\n  enabled: false");
        Files.writeString(root.resolve("config/cloudburst-global.yml"), config);
        CloudServer server = new CloudServer(root, plugins, root.resolve("worlds"),
            Map.of("server-ip", "127.0.0.1"), "en_US");
        AtomicBoolean running = new AtomicBoolean(true);
        Thread.ofPlatform().daemon().start(() -> {
            try { while (System.in.read() != -1) { } } catch (Exception ignored) { }
            running.set(false);
        });
        try {
            if (!server.initialize()) throw new IllegalStateException("Server initialization failed");
            server.getEventManager().fire(new ServerLoadEvent(ServerLoadType.STARTUP));
            while (running.get()) {
                ((CloudGlobalScheduler) server.getGlobalScheduler()).tick();
                Thread.sleep(50);
            }
        } finally { server.forceShutdown(); }
    }
}
