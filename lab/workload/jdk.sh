# Single-file source launch (Java 11+): no build step, the JDK's own JSSE stack
# is what produces the handshake.
cat > /tmp/Fetch.java <<'JAVA'
import java.net.*; import java.io.*;
public class Fetch {
  public static void main(String[] a) {
    for (String h : new String[]{"https://example.com", "https://github.com"}) {
      try (InputStream in = new URL(h).openStream()) { in.readAllBytes(); }
      catch (Exception e) { }
    }
  }
}
JAVA
java /tmp/Fetch.java 2>/dev/null || true
