package local.phonebridge;
import java.io.*;
import java.util.zip.GZIPOutputStream;
public final class RemotePolicyTest {
  public static void main(String[] args) throws Exception {
    ReleaseVersion stable = ReleaseVersion.parse("1.3.0");
    ReleaseVersion alpha = ReleaseVersion.parse("1.4.0-alpha1"), next = ReleaseVersion.parse("v1.4.0");
    if (stable.accepts(alpha, true, false) || stable.accepts(alpha, false, false)
        || !alpha.accepts(next, false, false)
        || !alpha.accepts(ReleaseVersion.parse("1.4.0-alpha2"), true, false)
        || !ReleaseVersion.parse("1.4.0-alpha2").accepts(ReleaseVersion.parse("1.4.0-alpha3"),true,false)
        || stable.accepts(ReleaseVersion.parse("1.4.0-alpha3"),true,false)
        || !alpha.apk().equals("Nexora-1.4.0-alpha1.apk"))
      throw new AssertionError();
    ByteArrayOutputStream o = new ByteArrayOutputStream();
    try (GZIPOutputStream z = new GZIPOutputStream(o)) {
      z.write(new byte[524289]);
    }
    try {
      RemoteWire.inflate(o.toByteArray());
      throw new AssertionError("decompression limit");
    } catch (IOException expected) {
    }
    System.out.println("Remote Apps release policy, patch decompression bound OK");
  }
}
