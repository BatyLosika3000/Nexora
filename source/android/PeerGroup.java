package local.phonebridge;

import android.net.wifi.p2p.*;
import android.os.*;
import java.net.*;

// All framework callbacks and state transitions run on the main looper.
// The worker only receives an immutable, verified interface snapshot.
final class PeerGroup {
 static final class Path {
  final InetAddress local,host;
  Path(InetAddress l,InetAddress h){local=l;host=h;}
 }
 private final Direct parent;
 private final Hotspot service;
 private final String ssid,key;
 private WifiP2pManager manager;
 private WifiP2pManager.Channel channel;
 private boolean requested,closed,joined;
 private volatile boolean cancelled;
 private Path published;
 private final Runnable tick=this::poll;
 private final Runnable timeout=()->fail("timeout");
 PeerGroup(Direct p,Hotspot h,String name,String password){
  parent=p;service=h;ssid=name;key=password;
 }
 void start(){service.main.post(this::open);}
 void close(){cancelled=true;service.main.post(this::dispose);}
 private void open(){
  if(cancelled)return;
  try{
   manager=service.getSystemService(WifiP2pManager.class);
   if(manager==null){fail("unsupported");return;}
   channel=manager.initialize(service,Looper.getMainLooper(),()->fail("channel"));
   if(channel==null){fail("channel");return;}
   service.main.postDelayed(timeout,9000);
   manager.requestGroupInfo(channel,g->{
    if(cancelled)return;
    if(g!=null){fail("busy");return;}
    connect();
   });
  }catch(RuntimeException e){fail("permission");}
 }
 private void connect(){
  try{
   WifiP2pConfig config=new WifiP2pConfig.Builder().setNetworkName(ssid)
     .setPassphrase(key).enablePersistentMode(false).build();
   manager.connect(channel,config,new WifiP2pManager.ActionListener(){
    public void onSuccess(){if(!cancelled){requested=true;poll();}}
    public void onFailure(int code){requested=false;fail(code==WifiP2pManager.BUSY?"busy":code==WifiP2pManager.P2P_UNSUPPORTED?"unsupported":"connect");}
   });
   requested=true;
  }catch(RuntimeException e){fail("permission");}
 }
 private boolean ours(WifiP2pGroup group){
  return group!=null&&!group.isGroupOwner()&&ssid.equals(group.getNetworkName());
 }
 private void poll(){
  if(cancelled)return;
  try{
   manager.requestGroupInfo(channel,g->{
    if(cancelled)return;
    if(g==null){if(joined)fail("lost");else again();return;}
    if(!ours(g)){requested=false;fail("busy");return;}
    joined=true;
    try{
     manager.requestConnectionInfo(channel,info->{
      if(cancelled)return;
      if(info!=null&&info.groupFormed&&!info.isGroupOwner){
       Path found=path(g.getInterface(),info.groupOwnerAddress);
       if(found!=null){
        service.main.removeCallbacks(timeout);
        if(published==null){published=found;parent.peerEvent(this,found,"linked");}
        else if(!published.local.equals(found.local)||!published.host.equals(found.host)){fail("lost");return;}
       }else if(published!=null){fail("lost");return;}
      }else if(published!=null){fail("lost");return;}
      again();
     });
    }catch(RuntimeException e){fail("channel");}
   });
  }catch(RuntimeException e){fail("channel");}
 }
 static Path path(String iface,InetAddress host){
  if(iface==null||!(host instanceof Inet4Address)||!host.isSiteLocalAddress())return null;
  try{
   NetworkInterface nic=NetworkInterface.getByName(iface);
   if(nic==null)return null;
   for(InterfaceAddress ip:nic.getInterfaceAddresses()){
    InetAddress local=ip.getAddress();
    if(PeerRoute.matches(local,host,ip.getNetworkPrefixLength()))return new Path(local,host);
   }
  }catch(Exception ignored){}
  return null;
 }
 private void again(){if(!cancelled)service.main.postDelayed(tick,published==null?300:5000);}
 private void fail(String why){
  if(cancelled)return;
  cancelled=true;
  parent.peerEvent(this,null,why);
  dispose();
 }
 private void finish(){
  if(closed)return;
  closed=true;
  try{if(channel!=null)channel.close();}catch(RuntimeException ignored){}
 }
 private void dispose(){
  service.main.removeCallbacks(tick);service.main.removeCallbacks(timeout);
  if(closed)return;
  if(!requested||channel==null){finish();return;}
  requested=false;
  service.main.postDelayed(this::finish,1800);
  WifiP2pManager.ActionListener end=new WifiP2pManager.ActionListener(){
   public void onSuccess(){finish();}
   public void onFailure(int code){finish();}
  };
  try{
   manager.requestGroupInfo(channel,g->{
    if(closed)return;
    try{
     if(ours(g))manager.removeGroup(channel,end);
     else if(g==null&&!joined)manager.cancelConnect(channel,end);
     else finish();
    }catch(RuntimeException e){finish();}
   });
  }catch(RuntimeException e){finish();}
 }
}
