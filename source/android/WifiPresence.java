package local.phonebridge;
import android.content.Context;
import android.net.*;
import java.net.*;
import java.util.LinkedHashSet;
import org.json.JSONObject;
final class WifiPresence {
 static void write(Context c, JSONObject target)throws Exception {
  LinkedHashSet<String> ips=new LinkedHashSet<>();
  boolean known=false;
  try {
   ConnectivityManager cm=c.getSystemService(ConnectivityManager.class);
   for(Network n:cm.getAllNetworks()){
    NetworkCapabilities caps=cm.getNetworkCapabilities(n);
    if(caps==null||!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
       ||!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
       ||!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET))continue;
    LinkProperties lp=cm.getLinkProperties(n);if(lp==null)continue;
    for(LinkAddress la:lp.getLinkAddresses()){
     InetAddress ip=la.getAddress();
     if(ip instanceof Inet4Address&&ip.isSiteLocalAddress())ips.add(ip.getHostAddress());
    }
   }
   known=true;
  }catch(RuntimeException ignored){}
  target.put("WiFiIPv4Known",known).put("WiFiIPv4",android.text.TextUtils.join(",",ips));
 }
}
