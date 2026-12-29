import java.io.BufferedReader;
import java.io.InputStream;
import java.io.InputStreamReader;
import org.allaymc.api.server.Server;
import org.allaymc.server.Allay;

/** Test-only launcher that stops Allay through its server lifecycle API. */
public final class Headless {
    public static void main(String[] args) throws Exception {
        InputStream control = System.in;
        System.setIn(InputStream.nullInputStream());
        Thread.ofPlatform().daemon().start(() -> {
            try (var reader = new BufferedReader(new InputStreamReader(control))) {
                reader.readLine();
                Server.getInstance().shutdown();
            } catch (Exception failure) { System.err.println(failure); }
        });
        Allay.main(new String[0]);
    }
}
