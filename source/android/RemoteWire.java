package local.phonebridge;

import java.io.*;
import java.util.zip.GZIPInputStream;
import java.security.SecureRandom;
import javax.crypto.spec.SecretKeySpec;

// Reuse the exact Nexora control envelope on the short-lived reverse channel.
final class RemoteWire {
  private final SecretKeySpec key;
  private final SecureRandom rng;
  private final DataInputStream input;
  private final DataOutputStream output;

  RemoteWire(byte[] secret, SecureRandom rng, InputStream in, OutputStream out) throws IOException {
    if (secret.length != 32)
      throw new IOException();
    this.key = new SecretKeySpec(secret, "AES");
    this.rng = rng;
    input = new DataInputStream(in);
    output = new DataOutputStream(out);
  }
  String round(String data) throws Exception {
    return new String(ControlFrame.exchangeBounded(key, rng, data.getBytes("UTF-8"), input, output,660000), "UTF-8");
  }
  static String inflate(byte[] packed) throws IOException {
    try (GZIPInputStream z = new GZIPInputStream(new ByteArrayInputStream(packed))) {
      ByteArrayOutputStream data = new ByteArrayOutputStream();
      byte[] buf = new byte[4096];
      int n;
      while ((n = z.read(buf)) != -1) {
        if (n + data.size() > 512 * 1024)
          throw new IOException();
        data.write(buf, 0, n);
      }
      return data.toString("UTF-8");
    }
  }
}
