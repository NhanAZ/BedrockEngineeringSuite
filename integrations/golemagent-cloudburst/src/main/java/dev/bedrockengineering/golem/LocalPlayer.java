package dev.bedrockengineering.golem;

import com.google.gson.Gson;
import io.netty.channel.Channel;
import io.netty.channel.embedded.EmbeddedChannel;
import java.net.InetAddress;
import java.net.InetSocketAddress;
import java.net.SocketAddress;
import java.nio.charset.StandardCharsets;
import java.security.KeyPair;
import java.nio.ByteBuffer;
import java.util.Base64;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicReference;
import java.util.concurrent.locks.LockSupport;
import org.cloudburstmc.protocol.bedrock.BedrockServerSession;
import org.cloudburstmc.protocol.bedrock.data.auth.AuthType;
import org.cloudburstmc.protocol.bedrock.data.auth.CertificateChainPayload;
import org.cloudburstmc.protocol.bedrock.packet.LoginPacket;
import org.cloudburstmc.protocol.bedrock.util.EncryptionUtils;
import org.cloudburstmc.server.CloudServer;
import org.cloudburstmc.server.network.ProtocolInfo;
import org.cloudburstmc.server.network.nethernet.CloudNetherNetServerInitializer;
import org.cloudburstmc.server.network.nethernet.CloudNetherNetPeer;
import org.cloudburstmc.server.player.AuthenticatedPlayerData;
import org.cloudburstmc.server.player.CloudPlayer;
import org.jose4j.jws.AlgorithmIdentifiers;
import org.jose4j.jws.JsonWebSignature;

/** A server-local player using an in-memory channel, with no network listener. */
final class LocalPlayer {
    private final EmbeddedChannel channel;
    private final CloudPlayer player;

    private static final class LocalChannel extends EmbeddedChannel {
        private final InetSocketAddress address;
        LocalChannel(CloudNetherNetServerInitializer initializer, InetSocketAddress address) {
            super(initializer);
            this.address = address;
        }
        @Override protected SocketAddress remoteAddress0() { return address; }
    }

    private LocalPlayer(EmbeddedChannel channel, CloudPlayer player) {
        this.channel = channel;
        this.player = player;
    }

    CloudPlayer player() { return player; }

    private static InetSocketAddress localAddress() {
        // Documentation-only IPv6 space keeps synthetic sessions distinct from real peers.
        UUID id = UUID.randomUUID();
        byte[] bytes = ByteBuffer.allocate(16).putInt(0x20010db8)
            .putLong(id.getMostSignificantBits()).putInt((int)id.getLeastSignificantBits()).array();
        try { return new InetSocketAddress(InetAddress.getByAddress(bytes), 0); }
        catch (java.net.UnknownHostException impossible) { throw new IllegalStateException(impossible); }
    }

    static LocalPlayer spawn(CloudServer server, String name) {
        var sessionRef = new AtomicReference<BedrockServerSession>();
        var initializer = new CloudNetherNetServerInitializer(sessionRef::set) {
            @Override protected org.cloudburstmc.protocol.bedrock.BedrockPeer createPeer(Channel channel) {
                return new CloudNetherNetPeer(channel, this::createSession) {
                    @Override public long getPing() { return 0; }
                };
            }
        };
        var channel = new LocalChannel(initializer, localAddress());
        CloudPlayer player = null;
        try {
            var session = sessionRef.get();
            if (session == null) throw new IllegalStateException("Local session was not initialized");
            session.setCodec(ProtocolInfo.getDefaultPacketCodec());
            player = new CloudPlayer(session, identity(name));
            var local = new LocalPlayer(channel, player);
            server.addPlayer(channel.remoteAddress(), player);
            player.loadLoginData();
            if (!player.isConnected()) throw new IllegalStateException("Local login was rejected");
            player.startGame(player.getLocation());
            player.setChunkRadius(8);
            long deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(20);
            while (player.isConnected() && !player.isSpawned() && System.nanoTime() < deadline) {
                player.getLevel().promoteReadyChunks();
                player.flushNetworkUpdates();
                local.drain();
                LockSupport.parkNanos(1_000_000);
            }
            if (!player.isSpawned()) throw new IllegalStateException("Local spawn did not complete");
            player.completeClientInitialization();
            local.drain();
            if (!player.isOnline()) throw new IllegalStateException("Local player disconnected");
            return local;
        } catch (RuntimeException | Error failure) {
            if (player != null) player.close();
            channel.finishAndReleaseAll();
            throw failure;
        }
    }

    private void drain() {
        channel.runPendingTasks();
        channel.runScheduledPendingTasks();
        channel.releaseOutbound();
    }

    void close() {
        try { player.close(); }
        finally { channel.finishAndReleaseAll(); }
    }

    private static AuthenticatedPlayerData identity(String name) {
        try {
            KeyPair key = EncryptionUtils.createKeyPair();
            String publicKey = Base64.getEncoder().encodeToString(key.getPublic().getEncoded());
            long now = System.currentTimeMillis() / 1000;
            String chain = sign(key, publicKey, Map.of("identityPublicKey", publicKey,
                "extraData", Map.of("displayName", name, "identity", UUID.randomUUID().toString(), "XUID", ""),
                "nbf", now - 60, "exp", now + 3600));
            var claims = new java.util.HashMap<String, Object>();
            claims.put("LanguageCode", "en_US");
            claims.put("GameVersion", ProtocolInfo.getDefaultMinecraftVersion());
            claims.put("ServerAddress", "127.0.0.1");
            claims.put("SkinId", "local");
            claims.put("SkinResourcePatch", Base64.getEncoder().encodeToString(
                "{\"geometry\":{\"default\":\"geometry.humanoid.custom\"}}".getBytes(StandardCharsets.UTF_8)));
            claims.put("SkinData", Base64.getEncoder().encodeToString(new byte[64 * 64 * 4]));
            claims.put("SkinImageWidth", 64); claims.put("SkinImageHeight", 64);
            claims.put("CapeId", ""); claims.put("CapeData", "");
            claims.put("CapeImageWidth", 0); claims.put("CapeImageHeight", 0);
            claims.put("SkinGeometryData", ""); claims.put("SkinAnimationData", "");
            claims.put("SkinColor", "#0"); claims.put("ArmSize", "wide"); claims.put("ProfileHash", "");
            LoginPacket login = new LoginPacket();
            login.setProtocolVersion(ProtocolInfo.getDefaultProtocolVersion());
            login.setAuthPayload(new CertificateChainPayload(List.of(chain), AuthType.SELF_SIGNED));
            login.setClientJwt(sign(key, publicKey, claims));
            return AuthenticatedPlayerData.read(login);
        } catch (Exception failure) { throw new IllegalStateException("Cannot create local identity", failure); }
    }

    private static String sign(KeyPair key, String publicKey, Map<String, Object> claims) throws Exception {
        var signature = new JsonWebSignature();
        signature.setAlgorithmHeaderValue(AlgorithmIdentifiers.ECDSA_USING_P384_CURVE_AND_SHA384);
        signature.setHeader("x5u", publicKey);
        signature.setPayload(new Gson().toJson(claims));
        signature.setKey(key.getPrivate());
        return signature.getCompactSerialization();
    }
}
