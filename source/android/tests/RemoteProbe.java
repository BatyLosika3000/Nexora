package local.phonebridge;

import java.security.SecureRandom;
import java.util.Base64;
import java.util.regex.*;

// Real ControlFrame/RemoteWire peer over a local pipe. No Android runtime required.
public final class RemoteProbe {
  static String request(String op, String arg) {
    return "{\"Install\":\"test-install\",\"Remote\":{\"Op\":\"" + op + "\"" + arg + "}}";
  }
  public static void main(String[] args) throws Exception {
    RemoteWire wire =
        new RemoteWire(Base64.getUrlDecoder().decode(args[0]), new SecureRandom(), System.in, System.out);
    if(!wire.round(request("desktop","")).contains("\"OK\""))throw new AssertionError("grant");
    if(!wire.round(request("home",",\"Rev\":1")).contains("unsupported"))throw new AssertionError("legacy");
    String arg=",\"Rev\":1";
    String reply=wire.round(request("frame",arg));
    StringBuilder data=new StringBuilder();
    for(;;){
      Matcher m=Pattern.compile("\"Data\":\"([A-Za-z0-9+/=]+)\"").matcher(reply);
      if(!m.find())throw new AssertionError(reply);
      data.append(m.group(1));
      if(!reply.contains("\"More\""))break;
      reply=wire.round(request("part",""));
    }
    byte[] frame=Base64.getDecoder().decode(data.toString());
    if(frame.length!=40000)throw new AssertionError("length");
    for(byte b:frame)if(b!=9)throw new AssertionError("data");
    if(!wire.round(request("frame",arg)).contains("Same"))throw new AssertionError("idle");
    if(!wire.round(request("click",arg+",\"X\":347,\"Y\":9570")).contains("\"OK\""))throw new AssertionError("click");
    if(!wire.round(request("type",arg+",\"Text\":\"Привет\"")).contains("\"OK\""))throw new AssertionError("input");
    if(!wire.round(request("click",arg+",\"X\":10000")).contains("stale"))throw new AssertionError("bounds");
    String wrong = "{\"Install\":\"alien\",\"Remote\":{\"Op\":\"home\"}}";
    try {
      wire.round(wrong);
      throw new AssertionError("different install accepted");
    } catch (java.io.IOException expected) {
    }
  }
}
