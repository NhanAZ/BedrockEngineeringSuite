package dev.bedrockengineering.golem;

import cn.nukkit.Player;
import cn.nukkit.Server;
import cn.nukkit.entity.data.skin.Skin;
import cn.nukkit.network.CompressionProvider;
import cn.nukkit.network.SourceInterface;
import cn.nukkit.network.protocol.DataPacket;
import cn.nukkit.network.protocol.ProtocolInfo;
import cn.nukkit.network.session.NetworkPlayerSession;
import cn.nukkit.utils.Binary;
import cn.nukkit.utils.LoginChainData;
import com.google.gson.JsonObject;
import java.lang.reflect.Field;
import java.net.InetSocketAddress;
import java.security.PublicKey;
import java.util.Locale;
import java.util.UUID;

/** Server-local player with a null transport, created only on the server thread. */
final class SyntheticPlayer extends Player {
    private static final Field LOGIN_DATA;
    static {
        try {
            LOGIN_DATA = Player.class.getDeclaredField("loginChainData");
            LOGIN_DATA.setAccessible(true);
        } catch (ReflectiveOperationException e) { throw new ExceptionInInitializerError(e); }
    }

    private static final class LocalSession implements NetworkPlayerSession, SourceInterface {
        private SyntheticPlayer player;
        private CompressionProvider compression;
        @Override public NetworkPlayerSession getSession(InetSocketAddress address) { return this; }
        @Override public Player getPlayer() { return player; }
        @Override public void sendPacket(DataPacket packet) { }
        @Override public void sendImmediatePacket(DataPacket packet, Runnable callback) {
            if (callback != null) callback.run();
        }
        @Override public void disconnect(String reason) { }
        @Override public void setCompression(CompressionProvider value) { compression = value; }
        @Override public CompressionProvider getCompression() { return compression; }
        @Override public int getNetworkLatency(Player p) { return 0; }
        @Override public void close(Player p) { }
        @Override public void close(Player p, String reason) { }
        @Override public void setName(String name) { }
        @Override public boolean process() { return false; }
        @Override public void shutdown() { }
        @Override public void emergencyShutdown() { }
    }

    private record LocalIdentity(String name, UUID identity, Skin skin) implements LoginChainData {
        @Override public String getUsername() { return name; }
        @Override public UUID getClientUUID() { return identity; }
        @Override public String getIdentityPublicKey() { return ""; }
        @Override public long getClientId() { return 0; }
        @Override public String getServerAddress() { return "127.0.0.1"; }
        @Override public String getDeviceModel() { return "local"; }
        @Override public int getDeviceOS() { return 0; }
        @Override public String getDeviceId() { return "local"; }
        @Override public String getGameVersion() { return "local"; }
        @Override public int getGuiScale() { return 0; }
        @Override public String getLanguageCode() { return "en_US"; }
        @Override public String getXUID() { return ""; }
        @Override public boolean isXboxAuthed() { return false; }
        @Override public int getCurrentInputMode() { return 0; }
        @Override public int getDefaultInputMode() { return 0; }
        @Override public String getCapeData() { return ""; }
        @Override public int getUIProfile() { return 0; }
        @Override public JsonObject getRawData() { return new JsonObject(); }
        @Override public String getTitleId() { return ""; }
        @Override public String getMinecraftId() { return ""; }
        @Override public String getWaterdogXUID() { return null; }
        @Override public String getWaterdogIP() { return null; }
    }

    private SyntheticPlayer(LocalSession session, InetSocketAddress address) {
        super(session, 0L, address);
        session.player = this;
    }

    static SyntheticPlayer spawn(Server server, String name, int port) {
        var address = new InetSocketAddress("127.0.0.1", port);
        var player = new SyntheticPlayer(new LocalSession(), address);
        player.protocol = ProtocolInfo.CURRENT_PROTOCOL;
        var identity = UUID.randomUUID();
        var skin = new Skin();
        skin.setSkinId("server-local");
        skin.setSkinData(new byte[64 * 64 * 4]);
        skin.setGeometryData("{}");
        player.username = player.displayName = name;
        player.iusername = name.toLowerCase(Locale.ROOT);
        player.uuid = identity;
        player.rawUUID = Binary.writeUUID(identity);
        player.setSkin(skin);
        try {
            LOGIN_DATA.set(player, new LocalIdentity(name, identity, skin));
            server.addPlayer(address, player);
            player.processLogin();
            if (!player.isConnected()) throw new IllegalStateException("Player login was rejected");
            player.completeLoginSequence();
            if (!player.isOnline()) throw new IllegalStateException("Player login did not complete");
            player.doFirstSpawn();
            return player;
        } catch (IllegalAccessException e) {
            throw new IllegalStateException("Cannot initialize local identity", e);
        } catch (RuntimeException | Error failure) {
            if (player.isConnected()) player.close("", "Local simulation failed", false);
            throw failure;
        }
    }
}
