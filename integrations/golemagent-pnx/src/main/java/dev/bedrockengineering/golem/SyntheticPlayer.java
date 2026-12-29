package dev.bedrockengineering.golem;

import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.security.SecureRandom;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.cloudburstmc.protocol.bedrock.BedrockServerSession;
import org.cloudburstmc.protocol.bedrock.data.*;
import org.cloudburstmc.protocol.bedrock.data.skin.ImageData;
import org.cloudburstmc.protocol.bedrock.data.skin.Skin;
import org.cloudburstmc.protocol.bedrock.packet.BedrockPacket;
import org.cloudburstmc.protocol.bedrock.util.ChainValidationResult;
import org.powernukkitx.Player;
import org.powernukkitx.PlayerHandle;
import org.powernukkitx.Server;
import org.powernukkitx.network.process.auth.ClientChainData;

/** A server-local player. No network peer or real account is used. */
final class SyntheticPlayer extends Player {
    private static final SecureRandom RANDOM = new SecureRandom();

    private static final class LocalSession extends BedrockServerSession {
        private boolean open = true;
        private final InetSocketAddress address;

        LocalSession(int port) {
            super(null, 0);
            address = new InetSocketAddress("127.0.0.1", port);
        }

        @Override public SocketAddress getSocketAddress() { return address; }
        @Override public boolean isConnected() { return open; }
        @Override public void sendPacket(BedrockPacket packet) { }
        @Override public void sendPacketImmediately(BedrockPacket packet) { }
        @Override public void disconnect(String reason, boolean notify) { open = false; }
        @Override public void close(String reason) { open = false; }
    }

    private SyntheticPlayer(LocalSession session, PlayerInfo info) {
        super(session, info);
    }

    static SyntheticPlayer spawn(Server server, String name, int port) {
        UUID identity = UUID.randomUUID();
        String xuid;
        do {
            xuid = Long.toString(100_000_000_000_000L + RANDOM.nextLong(900_000_000_000_000L));
        } while (server.getOnlinePlayers().containsKey(Server.uuidFromXUID(xuid)) ||
            server.hasOfflinePlayerData(Server.uuidFromXUID(xuid)));
        var claims = new ChainValidationResult(false, Map.of(
            "identityPublicKey", "server-local",
            "extraData", Map.of("displayName", name, "identity", identity.toString(), "XUID", xuid)
        )).identityClaims();
        var client = new ClientChainData(0, false, InputMode.values()[0], InputMode.values()[0],
            "local", "local", BuildPlatform.values()[0], "local", GraphicsMode.values()[0],
            0, false, "en_US", 8, MemoryTier.values()[0], "", "", "", PlatformType.values()[0],
            identity, "127.0.0.1", name, false, UserInterfaceProfile.values()[0], false, 0, Map.of());
        var skin = Skin.builder().skinId("server-local").skinData(ImageData.of(new byte[64 * 64 * 4]))
            .capeData(ImageData.EMPTY).skinResourcePatch("{\"geometry\":{\"default\":\"geometry.humanoid.custom\"}}")
            .geometryData("{}").animationData("").animations(List.of()).personaPieces(List.of()).tintColors(List.of()).build();
        var session = new LocalSession(port);
        var player = new SyntheticPlayer(session, new PlayerInfo(claims, client, skin, false));
        player.setPlayerHandle(new PlayerHandle(player));
        try {
            server.onPlayerLogin((InetSocketAddress) session.getSocketAddress(), player);
            if (!player.isConnected()) throw new IllegalStateException("Player login was rejected");
            player.processLogin();
            if (!player.isOnline()) throw new IllegalStateException("Player login did not complete");
            server.addOnlinePlayer(player);
            server.onPlayerCompleteLoginSequence(player);
            player.doFirstSpawn();
            player.onPlayerLocallyInitialized();
            return player;
        } catch (RuntimeException | Error failure) {
            if (player.isConnected()) player.close("Local simulation failed");
            throw failure;
        }
    }
}
