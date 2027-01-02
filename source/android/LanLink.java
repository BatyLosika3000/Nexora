package local.phonebridge;
import android.net.*;
import android.content.Context;
import android.os.SystemClock;
import android.util.Base64;
import java.net.*;
import java.io.*;
import java.util.*;
import javax.crypto.Mac;
import javax.crypto.spec.SecretKeySpec;
import java.security.MessageDigest;
import org.json.JSONObject;

// Only directly attached private IPv4 Wi-Fi. No external service or default
// network fallback. Discovery messages are authenticated and never carry a key.
final class LanLink {
 static final int PORT=47521;
 static volatile Socket socket;
 static String peer="";static volatile String lastHost="";
 static volatile long lastOK;
 static volatile Endpoint endpoint;
 static volatile long routeUntil;
 static void networkChanged(){
  routeUntil=0;Endpoint e=endpoint;
  if(e!=null)e.pulse.reset();
 }
 static void advertise(JSONObject b)throws Exception{
  Endpoint e=endpoint;
  String host=lastHost;
  if(e==null||e.closed||e.udp==null||host.isEmpty()||!connected())return;
  byte[] token=new byte[16];Link.rng.nextBytes(token);
  long now=SystemClock.elapsedRealtime();
  synchronized(e.pulse){
   if(e.pulse.issue(host,now,token)){
    b.put("LanTicket",Base64.encodeToString(token,Base64.NO_WRAP));
    b.put("LanProbe",!e.pulse.confirmed(host,now));
   }
  }
 }
 static boolean eventsReady(){
  Endpoint e=endpoint;
  return e!=null&&!e.closed&&e.udp!=null&&e.pulse.confirmed(lastHost,SystemClock.elapsedRealtime());
 }
 static final Object guard=new Object();
 static boolean connected(){return lastOK!=0&&SystemClock.elapsedRealtime()-lastOK<RadioTiming.QUIET_LEASE_MS;}
 static boolean privateIP(String value){
  if(value==null||!value.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}"))return false;
  String[] parts=value.split("\\.");int[] n=new int[4];
  for(int i=0;i<4;i++){n[i]=Integer.parseInt(parts[i]);if(n[i]>255)return false;}
  return n[0]==10||(n[0]==172&&n[1]>=16&&n[1]<=31)||(n[0]==192&&n[1]==168);
 }
 static void end(){synchronized(guard){routeUntil=0;Socket c=socket;socket=null;if(c!=null)try{c.close();}catch(IOException ignored){}Endpoint current=endpoint;endpoint=null;if(current!=null)current.close();peer="";lastOK=0;lastHost="";}}
 static final class Path{
  final Network net;final InetAddress local;final IpPrefix prefix;final int bits;
  Path(Network n,LinkAddress a){net=n;local=a.getAddress();bits=a.getPrefixLength();prefix=new IpPrefix(local,bits);}
  boolean contains(InetAddress host){return privateIP(host.getHostAddress())&&!host.equals(local)&&prefix.contains(host);}
 }
 static List<Path> paths(){
  ArrayList<Path> result=new ArrayList<>();
  ConnectivityManager cm=Personal.app.getSystemService(ConnectivityManager.class);
  for(Network n:cm.getAllNetworks()){
   NetworkCapabilities caps=cm.getNetworkCapabilities(n);
   if(caps==null||!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)||!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN))continue;
   LinkProperties lp=cm.getLinkProperties(n);if(lp==null)continue;
   for(LinkAddress la:lp.getLinkAddresses())if(la.getAddress() instanceof Inet4Address&&privateIP(la.getAddress().getHostAddress())&&la.getPrefixLength()>0&&la.getPrefixLength()<=30)result.add(new Path(n,la));
  }
  return result;
 }
 static byte[] mac(byte[] key,String label,byte[] nonce,byte[] address)throws Exception{
  Mac h=Mac.getInstance("HmacSHA256");h.init(new SecretKeySpec(key,"HmacSHA256"));h.update(label.getBytes("US-ASCII"));h.update(nonce);if(address!=null)h.update(address);return h.doFinal();
 }
 static String localAddress(){
  try{Endpoint current=endpoint;if(current!=null&&!current.closed)return current.path.local.getHostAddress();List<Path> p=paths();return p.isEmpty()?"":p.get(0).local.getHostAddress();}catch(Exception e){return "";}
 }
 static Path selectPath(String oldPC)throws Exception{
  List<Path> routes=paths();if(routes.isEmpty())throw new IOException("LAN unavailable");
  if(privateIP(oldPC)){InetAddress host=InetAddress.getByName(oldPC);for(Path path:routes)if(path.contains(host))return path;}
  return routes.get(0);
 }
 // The endpoint guard serializes changes. Never call this before the
 // reverse handshake has authenticated a private on-link peer.
 static boolean replaceAuthenticated(java.util.concurrent.ArrayBlockingQueue<Socket> pending,Socket next,Socket previous){
  Socket stale=pending.poll();
  if(stale!=null&&stale!=next)try{stale.close();}catch(IOException ignored){}
  if(!pending.offer(next)){try{next.close();}catch(IOException ignored){}return false;}
  if(previous!=null&&previous!=next)try{previous.close();}catch(IOException ignored){}
  return true;
 }
 static final class Endpoint implements Closeable {
  final LanPulse pulse=new LanPulse();
  final Path path;final byte[] key;final ServerSocket tcp;volatile DatagramSocket udp;volatile boolean closed;
  final java.util.concurrent.ArrayBlockingQueue<Socket> pending=new java.util.concurrent.ArrayBlockingQueue<>(1);
  Endpoint(Path p,byte[] k)throws IOException{
   path=p;key=k;tcp=new ServerSocket();try{tcp.setReuseAddress(true);tcp.bind(new InetSocketAddress(path.local,PORT),4);}catch(IOException e){tcp.close();throw e;}
   Thread thread=new Thread(this::discovery,"Nexora-LAN-discovery");thread.setDaemon(true);thread.start();
   Thread acceptor=new Thread(this::acceptLoop,"Nexora-LAN-accept");acceptor.setDaemon(true);acceptor.start();
  }
  void discovery(){
   try(DatagramSocket u=new DatagramSocket(null)){
    udp=u;if(closed)return;
    path.net.bindSocket(u);u.setBroadcast(true);u.bind(new InetSocketAddress(PORT));
    byte[] b=new byte[49];DatagramPacket request=new DatagramPacket(b,b.length);
    while(!closed){
     request.setLength(b.length);u.receive(request);
     InetAddress remote=request.getAddress();
     if(request.getLength()==16){
      if(this==endpoint&&pulse.accept(remote.getHostAddress(),SystemClock.elapsedRealtime(),b,16)){
       Hotspot h=Hotspot.instance;if(h!=null)h.signal(true);
      }
      continue;
     }
     if(request.getLength()!=48||!path.contains(remote))continue;
     byte[] nonce=Arrays.copyOfRange(b,0,16);
     if(!MessageDigest.isEqual(Arrays.copyOfRange(b,16,48),mac(key,"Nexora reverse discovery v1 request",nonce,null)))continue;
     byte[] reply=new byte[48];System.arraycopy(nonce,0,reply,0,16);System.arraycopy(mac(key,"Nexora reverse discovery v1 response",nonce,path.local.getAddress()),0,reply,16,32);
     u.send(new DatagramPacket(reply,reply.length,remote,request.getPort()));
    }
   }catch(Exception ignored){}finally{udp=null;}
  }
  void acceptLoop(){
   while(!closed){
    try{
     Socket raw=authenticate();
     // authenticate() has verified the paired PC on this exact Wi-Fi.
     // A new connection supersedes a half-open old one. Wake a blocked
     // frame read immediately and never leave a stale pending socket ahead.
     synchronized(guard){
      if(closed){raw.close();continue;}
      if(!replaceAuthenticated(pending,raw,endpoint==this?socket:null))continue;
     }
     Hotspot h=Hotspot.instance;if(h!=null)h.signal(true);
    }catch(Exception ignored){}
   }
  }
  Socket accept()throws Exception{
   Socket raw=pending.poll(1500,java.util.concurrent.TimeUnit.MILLISECONDS);
   if(raw==null)throw new IOException("waiting for PC");
   return raw;
  }
  Socket authenticate()throws Exception{
   Socket raw=tcp.accept();
   try{
    if(closed||!path.contains(raw.getInetAddress()))throw new IOException("non-local peer");
    raw.setSoTimeout(2000);raw.setTcpNoDelay(true);
    DataInputStream in=new DataInputStream(raw.getInputStream());DataOutputStream out=new DataOutputStream(raw.getOutputStream());
    byte[] phone=new byte[32],pc=new byte[32],proof=new byte[32];Link.rng.nextBytes(phone);out.write(phone);out.flush();
    in.readFully(pc);in.readFully(proof);
    if(!MessageDigest.isEqual(proof,mac(key,"Nexora reverse PC v1",phone,pc)))throw new IOException("LAN authentication");
    out.write(mac(key,"Nexora reverse phone v1",phone,pc));out.flush();raw.setSoTimeout(10000);return raw;
   }catch(Exception e){try{raw.close();}catch(IOException ignored){}throw e;}
  }
  public void close(){closed=true;try{tcp.close();}catch(IOException ignored){}DatagramSocket u=udp;if(u!=null)u.close();Socket pendingSocket;while((pendingSocket=pending.poll())!=null)try{pendingSocket.close();}catch(IOException ignored){}}
 }
 static boolean allowed(String[] p){return PairStore.lan()&&PairStore.get().equals(String.join("|",p))&&Personal.prefs.getBoolean("automatic",false);}
 static JSONObject exchange(String[] p,byte[] json,boolean radio)throws Exception{
  if(!allowed(p))throw new IOException("LAN disabled");
  String next=p[2];if(!next.equals(peer)){end();peer=next;}
  try{
   Endpoint prior=endpoint;
   long now=SystemClock.elapsedRealtime();
   boolean cached=prior!=null&&!prior.closed&&now<routeUntil;
   Path path=cached?prior.path:selectPath(lastHost.isEmpty()?p[1]:lastHost);
   Endpoint current;
   synchronized(guard){if(!allowed(p))throw new IOException("LAN disabled");current=endpoint;
   if(current==null||current.closed||!current.path.local.equals(path.local)||!current.path.net.equals(path.net)||current.path.bits!=path.bits){
    end();peer=next;current=new Endpoint(path,Base64.decode(next,Base64.URL_SAFE|Base64.NO_WRAP|Base64.NO_PADDING));endpoint=current;
   }
   if(!cached)routeUntil=now+5000;
   }
   if(socket==null||socket.isClosed()||!current.pending.isEmpty()){
    Socket accepted=current.accept();
    synchronized(guard){
     if(endpoint!=current||!allowed(p)){accepted.close();throw new IOException("LAN stopped");}
     Socket newer=current.pending.poll();
     if(newer!=null){try{accepted.close();}catch(IOException ignored){}accepted=newer;}
     socket=accepted;
    }
   }
   final Socket c=socket;c.setSoTimeout(radio?2500:10000);java.util.concurrent.ScheduledFuture<?> watchdog=Link.watchdog.schedule(()->{try{c.close();}catch(IOException ignored){}},radio?4:12,java.util.concurrent.TimeUnit.SECONDS);
   JSONObject result;try{result=Link.frame(p,json,new DataInputStream(c.getInputStream()),new DataOutputStream(c.getOutputStream()));}finally{watchdog.cancel(false);}
   if(result==null)throw new IOException("LAN authentication");
   synchronized(guard){if(endpoint!=current||!allowed(p))throw new IOException("LAN stopped");lastHost=c.getInetAddress().getHostAddress();lastOK=SystemClock.elapsedRealtime();}return result;
  }catch(Exception ex){networkChanged();Socket c=socket;socket=null;if(c!=null)try{c.close();}catch(IOException ignored){}lastOK=0;throw ex;}
 }
}
