package local.phonebridge;

import android.net.*;
import android.net.wifi.WifiNetworkSpecifier;
import android.os.*;
import org.json.JSONObject;

// One app-scoped network request per authenticated transfer.
final class Direct {
 private final Hotspot owner;
 private String id="",state="";
 private long seen;
 private final IdleWindow idle=new IdleWindow();
 private final Runnable idleStop=()->{
  synchronized(Direct.this){if(idle.expired(SystemClock.elapsedRealtime()))close();}
 };
 private void resetIdle(){idle.reset();owner.main.removeCallbacks(idleStop);}

 private static final int REQUEST_MS=90000;
 private String requestedKey="",requestedLease="";
 private ConnectivityManager.NetworkCallback callback;
 private Network network,primary;
 private String reason="",peerStatus="";
 private PeerGroup peer;
 private PeerGroup.Path path;
 private boolean mobile;
 private boolean nativeEnabled(){
  return mobile&&Build.VERSION.SDK_INT>=29&&Personal.prefs.getBoolean("native_p2p",false)
    &&owner.getPackageManager().hasSystemFeature("android.hardware.wifi.direct");
 }
 static PeerGroup.Path path(String id){
  Hotspot h=Hotspot.instance;
  if(h==null)return null;
  synchronized(h.direct){return id.equals(h.direct.id)?h.direct.path:null;}
 }
 synchronized void peerEvent(PeerGroup source,PeerGroup.Path route,String status){
  if(source!=peer)return;
  path=route;peerStatus=status;state=route==null?"p2pFailed":"ready";
  // Publish the change without waiting for the next periodic Bluetooth poll.
  notifyReady();
 }
 private void notifyReady(){
  owner.signal();
 }
 private Network safePrimary(){
  mobile=false;reason="unknown";
  try{
   ConnectivityManager cm=owner.getSystemService(ConnectivityManager.class);
   Network n=cm.getActiveNetwork();
   NetworkCapabilities caps=cm.getNetworkCapabilities(n);
   if(caps==null){reason="unvalidated";return null;}
   boolean vpn=caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN);
   boolean wifi=caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI);
   boolean cell=caps.hasTransport(NetworkCapabilities.TRANSPORT_CELLULAR);
   // Some VPNs report only the tunnel. Never infer cellular from the mere
   // presence of a standby SIM. Protect a second visible Wi-Fi uplink too.
   if(vpn&&!wifi&&cell){
    for(Network other:cm.getAllNetworks()){
     NetworkCapabilities c=cm.getNetworkCapabilities(other);
     if(c!=null&&c.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
       &&c.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)
       &&c.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)){wifi=true;break;}
    }
   }
   android.net.wifi.WifiManager wm=owner.getSystemService(android.net.wifi.WifiManager.class);
   boolean dual=wifi&&Build.VERSION.SDK_INT>=31&&wm.isStaConcurrencyForLocalOnlyConnectionsSupported();
   reason=Uplink.check(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED),vpn,wifi,cell,wm.isWifiEnabled(),dual);
   mobile=reason.isEmpty()&&cell&&!wifi;
   return reason.isEmpty()?n:null;
  }catch(RuntimeException e){return null;}
 }
 private void protect(){
  if(primary!=null&&!primary.equals(safePrimary())){
   String current=id;close();id=current;state="protected";
  }
 }
 Direct(Hotspot h){owner=h;}
 private boolean enabled(){
  return Build.VERSION.SDK_INT>=29&&Personal.prefs.getBoolean("direct_wifi",false)
    &&owner.checkSelfPermission(Build.VERSION.SDK_INT>=33?"android.permission.NEARBY_WIFI_DEVICES":"android.permission.ACCESS_FINE_LOCATION")==0;
 }
 static Network get(String id){
  Hotspot h=Hotspot.instance;
  if(h==null)return null;
  synchronized(h.direct){return id.equals(h.direct.id)?h.direct.network:null;}
 }
 synchronized void beacon(JSONObject b)throws Exception{
  protect();
  if(idle.expired(SystemClock.elapsedRealtime()))close();
  boolean on=enabled();
  ConnectivityManager cm=owner.getSystemService(ConnectivityManager.class);
  NetworkCapabilities current=cm.getNetworkCapabilities(cm.getActiveNetwork());
  b.put("ReuseDirect",true);
  b.put("PhoneVPN",current!=null&&current.hasTransport(NetworkCapabilities.TRANSPORT_VPN));
  b.put("DirectSafe",on&&safePrimary()!=null).put("DirectReason",on?reason:"").put("DirectEnabled",on).put("DirectID",id).put("ActiveLease",requestedLease).put("DirectState",state);
  b.put("MobileOnly",on&&mobile).put("NativeCapable",on&&nativeEnabled()).put("PeerStatus",peerStatus);
 }
 synchronized void check(){protect();if(!enabled()||SystemClock.elapsedRealtime()-seen>25000)close();}
 synchronized void close(){
  resetIdle();
  if(peer!=null)peer.close();peer=null;path=null;peerStatus="";
  ConnectivityManager.NetworkCallback old=callback;
  requestedKey="";requestedLease="";callback=null;network=null;primary=null;id="";state="";
  if(old!=null)try{owner.getSystemService(ConnectivityManager.class).unregisterNetworkCallback(old);}catch(RuntimeException ignored){}
 }
 synchronized void update(JSONObject reply){
  if(owner.live&&enabled()&&(network!=null||path!=null)&&"ready".equals(state)&&id.equals(reply.optString("DirectHold"))){
   seen=SystemClock.elapsedRealtime();
   if(idle.expired(seen)){close();return;}
   if("1".equals(reply.optString("DirectHoldBatch"))){resetIdle();return;}
   if(idle.start(seen))owner.main.postDelayed(idleStop,IdleWindow.LIMIT_MS);
   return;
  }
  resetIdle();
  if(!reply.has("Drop")){if(!id.isEmpty())close();return;}
  JSONObject o=reply.optJSONObject("Drop");
  if(o==null)try{o=new JSONObject(reply.optString("Drop"));}catch(Exception ignored){close();return;}
  String next=o.optString("ID"),ssid=o.optString("DirectSSID"),key=o.optString("DirectKey"),lease=o.optString("DirectLease");
  if(lease.isEmpty())lease=key; // older Windows builds used a fresh PSK as generation ID
  boolean fileTransfer="file".equals(o.optString("Kind"))||("upload".equals(o.optString("Kind"))&&Upload.matches(next));
  if(!owner.live||!enabled()||o.optBoolean("Bluetooth")||!fileTransfer
     ||!lease.matches("[a-f0-9]{32}")||!next.matches("[a-f0-9]{32}")||!ssid.matches("DIRECT-[a-f0-9]{2}-PhoneBridge")||!key.matches("[a-f0-9]{32}")){close();return;}
  seen=SystemClock.elapsedRealtime();
  boolean usePeer=o.optBoolean("NativeP2P");
  if((network!=null||path!=null)&&"ready".equals(state)&&lease.equals(requestedLease)&&key.equals(requestedKey)&&usePeer==(peer!=null)){boolean changed=!id.equals(next);id=next;protect();if(changed)notifyReady();return;}
  if(next.equals(id)&&((lease.equals(requestedLease)&&key.equals(requestedKey)&&usePeer==(peer!=null))||"protected".equals(state)))return;
  close();id=next;requestedKey=key;requestedLease=lease;primary=safePrimary();
  if(primary==null){state="protected";return;}
  if(usePeer){
   peer=new PeerGroup(this,owner,ssid,key);
   if(!nativeEnabled()){state="p2pFailed";peerStatus="unsupported";return;}
   state="joining";peerStatus="joining";peer.start();return;
  }
  state="waiting";
  try{
   WifiNetworkSpecifier spec=new WifiNetworkSpecifier.Builder().setSsid(ssid).setWpa2Passphrase(key).build();
   NetworkRequest request=new NetworkRequest.Builder().addTransportType(NetworkCapabilities.TRANSPORT_WIFI)
     .removeCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET).setNetworkSpecifier(spec).build();
   final long started=SystemClock.elapsedRealtime();
   callback=new ConnectivityManager.NetworkCallback(){
    public void onAvailable(Network n){synchronized(Direct.this){protect();if(callback==this){network=n;state="ready";notifyReady();}}}
    public void onLost(Network n){synchronized(Direct.this){if(callback==this&&n.equals(network)){network=null;state="lost";notifyReady();}}}
    public void onUnavailable(){synchronized(Direct.this){if(callback==this){callback=null;network=null;state=SystemClock.elapsedRealtime()-started>=REQUEST_MS?"timeout":"unavailable";notifyReady();}}}
   };
   owner.getSystemService(ConnectivityManager.class).requestNetwork(request,callback,REQUEST_MS);
  }catch(RuntimeException ex){state="denied";}
 }
}
