package dev.bedrockengineering.golem;

import cn.nukkit.event.*;
import cn.nukkit.event.player.*;
import java.util.function.Consumer;

/** Lumi registers annotated listeners on its event bus. */
public final class NukkitEvents implements Listener {
    private final Class<? extends Event> type;
    private final Consumer<Event> observer;

    private NukkitEvents(Class<? extends Event> type, Consumer<Event> observer) {
        this.type = type;
        this.observer = observer;
    }

    static void register(NukkitGolemAgent agent, Class<? extends Event> type, Consumer<Event> observer) {
        agent.getServer().getPluginManager().registerEvents(new NukkitEvents(type, observer), agent);
    }

    private void observe(Event event) {
        if (event.getClass() == type) observer.accept(event);
    }

    @EventHandler(priority = EventPriority.MONITOR) public void join(PlayerJoinEvent event) { observe(event); }
    @EventHandler(priority = EventPriority.MONITOR) public void quit(PlayerQuitEvent event) { observe(event); }
    @EventHandler(priority = EventPriority.MONITOR) public void chat(PlayerChatEvent event) { observe(event); }
    @EventHandler(priority = EventPriority.MONITOR) public void teleport(PlayerTeleportEvent event) { observe(event); }
}
