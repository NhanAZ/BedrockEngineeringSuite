package dev.bedrockengineering.golem;

import cn.nukkit.event.Event;
import cn.nukkit.event.EventPriority;
import java.util.function.Consumer;

final class NukkitEvents {
    private NukkitEvents() { }

    static void register(NukkitGolemAgent agent, Class<? extends Event> type, Consumer<Event> observer) {
        agent.getServer().getPluginManager().registerEvent(type, agent, EventPriority.MONITOR,
            (listener, event) -> observer.accept(event), agent, false);
    }
}
