package local.phonebridge;
import android.app.*;
import android.content.*;
import android.database.Cursor;
import android.net.*;
import android.os.*;
import android.provider.MediaStore;
import android.webkit.MimeTypeMap;
import org.json.*;
import java.io.*;
import java.net.*;
import java.security.*;
import java.security.cert.X509Certificate;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;
import javax.net.ssl.*;

final class DropInbox {
 static final ExecutorService worker=Executors.newSingleThreadExecutor();
 static final AtomicBoolean checkingFiles=new AtomicBoolean();
 static final Handler ui=new Handler(Looper.getMainLooper());
 static volatile String transfer="";
 static String ack="",result="",running="",errorID="",errorCode="";static long retryAfter;
 static volatile String cancelled="";
 static ServerSocket listener;
 static Socket activeSocket;
 static synchronized void beacon(JSONObject b)throws Exception{
 if(listener!=null&&!listener.isClosed())b.put("ReverseID",running).put("ReverseIP",listener.getInetAddress().getHostAddress()).put("ReversePort",listener.getLocalPort());
 b.put("DropErrorID",errorID).put("DropError",errorCode);
 b.put("Chunked",true).put("DropVersion",1).put("DropAck",ack).put("DropResult",result);}
 static boolean validLink(String v){try{URI u=new URI(v);return v.length()<=4096&&("http".equals(u.getScheme())||"https".equals(u.getScheme()))&&u.getHost()!=null&&u.getUserInfo()==null;}catch(Exception e){return false;}}
 static synchronized JSONArray entries(Context c){try{return new JSONArray(c.getSharedPreferences("pb",0).getString("drop_inbox","[]"));}catch(Exception e){return new JSONArray();}}
 static synchronized JSONObject find(Context c,String id){JSONArray a=entries(c);for(int i=0;i<a.length();i++){JSONObject x=a.optJSONObject(i);if(x!=null&&id.equals(x.optString("ID")))return x;}return null;}
 static synchronized void put(Context c,JSONObject item,String pair)throws Exception{
  if(find(c,item.getString("ID"))!=null)return;
  item.put("Unread",true);
  JSONArray old=entries(c),next=new JSONArray().put(item);
  for(int i=0;i<old.length();i++){JSONObject e=old.optJSONObject(i);if(e!=null&&(i<31||e.optBoolean("Unread")))next.put(e);}
  SharedPreferences p=c.getSharedPreferences("pb",0);
  SharedPreferences.Editor editor=p.edit().putString("drop_inbox",next.toString());
  if("link".equals(item.optString("Kind"))){
   if(autoOpen(p))editor.putString("pending_link_id",item.getString("ID")).putString("pending_link_peer",pairTag(pair));
   else editor.remove("pending_link_id").remove("pending_link_peer");
  }
  if(!editor.commit())throw new IOException("inbox");
 }
 static synchronized JSONObject newestUnread(Context c){
  JSONArray a=entries(c);for(int i=0;i<a.length();i++){JSONObject e=a.optJSONObject(i);if(e!=null&&e.optBoolean("Unread"))return e;}return null;
 }
 static synchronized int unreadCount(Context c){
  JSONArray a=entries(c);int count=0;for(int i=0;i<a.length();i++){JSONObject e=a.optJSONObject(i);if(e!=null&&e.optBoolean("Unread"))count++;}return count;
 }
 static synchronized void markViewed(Context c,String id){
  JSONArray a=entries(c);
  for(int i=0;i<a.length();i++){JSONObject e=a.optJSONObject(i);if(e!=null&&id.equals(e.optString("ID")))try{e.put("Unread",false);}catch(JSONException ignored){}}
  JSONArray keep=new JSONArray();for(int i=0;i<a.length();i++){JSONObject e=a.optJSONObject(i);if(e!=null&&(i<32||e.optBoolean("Unread")))keep.put(e);}
  c.getSharedPreferences("pb",0).edit().putString("drop_inbox",keep.toString()).apply();
  clearIfOpened(c,id);
  CameraDrop.refreshUnread(c,false);
 }
 // The folder represents all received files, not just the newest one.
 // Explicitly opening that folder consumes all current file notifications;
 // independent unread links and the received-items history stay intact.
 static synchronized void markFilesViewed(Context c){markFileEvents(c,null);}
 private static synchronized void markFileEvents(Context c,Map<String,String> missing){
  JSONArray a=entries(c);boolean changed=false;
  for(int i=0;i<a.length();i++){
   JSONObject e=a.optJSONObject(i);
   if(e==null||!"file".equals(e.optString("Kind"))||!e.optBoolean("Unread"))continue;
   if(missing!=null&&!Objects.equals(missing.get(e.optString("ID")),e.optString("URI")))continue;
   try{e.put("Unread",false);changed=true;}catch(JSONException ignored){}
  }
  if(!changed)return;
  JSONArray keep=new JSONArray();
  for(int i=0;i<a.length();i++){JSONObject e=a.optJSONObject(i);if(e!=null&&(i<32||e.optBoolean("Unread")))keep.put(e);}
  c.getSharedPreferences("pb",0).edit().putString("drop_inbox",keep.toString()).apply();
  CameraDrop.refreshUnread(c,false);
 }
 // Event-driven checks only: no background polling or new storage permission.
 // Provider/permission failures are NOT treated as missing files.
 static void checkMissing(Context context){
  if(Build.VERSION.SDK_INT<29||!checkingFiles.compareAndSet(false,true))return;
  Context c=context.getApplicationContext();
  worker.execute(()->{
   try{
    if(!Environment.MEDIA_MOUNTED.equals(Environment.getExternalStorageState()))return;
    JSONArray a=entries(c);Map<String,String> missing=new HashMap<>();
    for(int i=0;i<a.length();i++){
     JSONObject e=a.optJSONObject(i);
     if(e==null||!"file".equals(e.optString("Kind"))||!e.optBoolean("Unread"))continue;
     String value=e.optString("URI");
     Uri uri=Uri.parse(value);
     if(!"content".equals(uri.getScheme())||!"media".equals(uri.getAuthority()))continue;
     if(fileMissing(c,uri))missing.put(e.optString("ID"),value);
    }
    if(!missing.isEmpty())markFileEvents(c,missing);
   }finally{checkingFiles.set(false);}
  });
 }
 private static boolean fileMissing(Context c,Uri uri){
  ContentResolver cr=c.getContentResolver();
  String[] columns=Build.VERSION.SDK_INT>=30
   ?new String[]{MediaStore.MediaColumns._ID,MediaStore.MediaColumns.RELATIVE_PATH,MediaStore.MediaColumns.IS_TRASHED}
   :new String[]{MediaStore.MediaColumns._ID,MediaStore.MediaColumns.RELATIVE_PATH};
  try(Cursor cur=cr.query(uri,columns,null,null,null)){
   if(cur==null)return false;
   if(!cur.moveToFirst())return true;
   String folder=cur.getString(1);
   if(folder!=null&&!folder.replaceAll("/+$","").equalsIgnoreCase("Download/PhoneBridge"))return true;
   if(Build.VERSION.SDK_INT>=30&&cur.getInt(2)!=0)return true;
  }catch(RuntimeException e){return false;}
  try(ParcelFileDescriptor file=cr.openFileDescriptor(uri,"r")){
   return false;
  }catch(FileNotFoundException e){return true;}catch(Exception e){return false;}
 }
 static boolean paired(Context c,String pair){return !pair.isEmpty()&&pair.equals(PairStore.get())&&c.getSharedPreferences("pb",0).getBoolean("automatic",false);}
 static synchronized void receive(Context context,String pair,JSONObject response,String session){
  if(response.optString("DropAcked").equals(ack)){ack="";result="";}
  if(!running.isEmpty()){
   if(!response.has("Drop")){cancelled=running;transfer=Lang.t("Передача остановлена");try{if(listener!=null)listener.close();if(activeSocket!=null)activeSocket.close();}catch(Exception ignored){}}
   return;
  }
  if(!response.has("Drop"))return;
  try{
   JSONObject o=new JSONObject(response.optString("Drop"));String id=o.getString("ID");
   if(!id.matches("[0-9a-f]{32}")||id.equals(errorID)&&SystemClock.elapsedRealtime()<retryAfter)return;
   Context c=context.getApplicationContext();
   if("upload".equals(o.optString("Kind")))return;
   if("clipboard".equals(o.optString("Kind"))){
    ack=id;result=ClipboardBridge.accept(c,pair,id,o.optString("Text"))?"ok":"error";
    Hotspot h=Hotspot.instance;if(h!=null)h.signal();return;
   }
   if(find(c,id)!=null){ack=id;result="ok";return;}
   if(!o.optBoolean("Bluetooth")&&!o.optString("DirectSSID").isEmpty()&&Direct.get(id)==null&&Direct.path(id)==null){transfer=Lang.t("Wi-Fi Direct · ожидаю подключения");return;}
   running=id;cancelled="";if(!id.equals(errorID)){errorID="";errorCode="";}
   worker.execute(()->{
    String status="";PowerManager.WakeLock wake=null;
    Runnable renew=null;
    try{
     wake=c.getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"PhoneBridge:Handoff");wake.setReferenceCounted(false);wake.acquire(150000);
     final PowerManager.WakeLock held=wake;
     renew=new Runnable(){public void run(){synchronized(held){if(held.isHeld()){held.acquire(150000);ui.postDelayed(this,90000);}}}};
     ui.postDelayed(renew,90000);
     if(!paired(c,pair))return;
     JSONObject entry=new JSONObject().put("ID",id).put("Kind",o.getString("Kind"));
     if("link".equals(o.getString("Kind"))){
      String url=o.getString("URL");if(!validLink(url))throw new IllegalArgumentException();
      entry.put("URL",url).put("Name",url).put("Channel",PairStore.lan()?"wifi":"bluetooth");
      long position=VideoPosition.parse(o.opt("VideoTime"));
      if(position>=0)entry.put("VideoTime",position);
     }else if("file".equals(o.getString("Kind"))){
      if(Build.VERSION.SDK_INT<29)throw new IllegalArgumentException();
      String name=o.getString("Name");long size=o.getLong("Size");
      if(name.isEmpty()||name.length()>300||name.matches(".*[\\\\/\\p{Cntrl}].*")||name.equals(".")||name.equals("..")||size<0||!o.getString("SHA256").matches("[a-f0-9]{64}")||!o.getString("Pin").matches("[a-f0-9]{64}")||!o.getString("Token").matches("[a-f0-9]{64}"))throw new IllegalArgumentException();
      String channel=o.optBoolean("Bluetooth")?"bluetooth":"wifi";
      CameraDrop.start(c,id,channel);
      Uri uri=receiveFile(c,pair,o,session,wake);
      if(o.optBoolean("ClipPhoto")&&mime(name).equals("image/png"))ClipboardBridge.acceptImage(c,pair,id,uri);
      entry.put("URI",uri.toString()).put("Name",name).put("Mime",mime(name)).put("Channel",channel);
     }else throw new IllegalArgumentException();
     if(!paired(c,pair))return;
     put(c,entry,pair);transfer=Lang.t("Получено с ПК");status="ok";openLinkIfActive(c,entry);
    }catch(IllegalArgumentException|SecurityException ex){transfer=Lang.t("Не удалось сохранить файл");status="error";}
     catch(Exception ex){
      android.util.Log.w("PhoneBridgeDrop","Receive retry: "+ex.getClass().getSimpleName());
      synchronized(DropInbox.class){
       errorID=id;
       errorCode=cancelled.equals(id)?"cancelled":ex instanceof java.net.SocketTimeoutException?"timeout":ex instanceof EOFException?"eof":ex instanceof IOException?"io":"other";
      }
      transfer=Lang.t("Wi-Fi · соединение прервано, ожидаю повтор");
      Hotspot h=Hotspot.instance;if(h!=null)h.signal();
     }
    finally{if("file".equals(o.optString("Kind"))){
      if(status.isEmpty()||cancelled.equals(id))CameraDrop.dismiss(id);
      else CameraDrop.finish(id,o.optString("Name"),"ok".equals(status));
     }
     if(wake!=null)synchronized(wake){if(renew!=null)ui.removeCallbacks(renew);if(wake.isHeld())try{wake.release();}catch(Exception ignored){}}synchronized(DropInbox.class){activeSocket=null;listener=null;if(cancelled.equals(id))transfer=Lang.t("Передача остановлена");running="";retryAfter=SystemClock.elapsedRealtime()+250;if(!status.isEmpty()){ack=id;result=status;errorID="";errorCode="";}}if(!status.isEmpty()){Hotspot h=Hotspot.instance;if(h!=null)h.signal();}}
   });
  }catch(Exception ignored){}
 }
 static String mime(String name){int n=name.lastIndexOf('.');String m=n<0?null:MimeTypeMap.getSingleton().getMimeTypeFromExtension(name.substring(n+1).toLowerCase(Locale.ROOT));return m==null?"application/octet-stream":m;}
 static String hex(byte[] b){return TransferProgress.hex(b);}
 static boolean local(String ip){if(!ip.matches("[0-9]{1,3}(\\.[0-9]{1,3}){3}"))return false;try{return InetAddress.getByName(ip).isSiteLocalAddress();}catch(Exception e){return false;}}
 static Uri receiveFile(Context c,String pair,JSONObject o,String session,PowerManager.WakeLock wake)throws Exception {
  if(o.optBoolean("Bluetooth")){
   transfer=Lang.t("Получение по Bluetooth");
   InputStream bt=new InputStream(){
    long offset;
    public int read()throws IOException{throw new IOException();}
    public int read(byte[] b,int start,int len)throws IOException{
     for(int attempt=0;attempt<3;attempt++){
      if(cancelled.equals(o.optString("ID"))||!paired(c,pair))throw new IOException("cancelled");
      try{
       JSONObject req=new JSONObject().put("Fetch",o.getString("ID")).put("FetchSession",session).put("Offset",offset);
       JSONObject reply=Link.exchange(pair.split("[|]"),req);
       if(reply==null||!o.getString("ID").equals(reply.optString("ID")))throw new IOException("expired");
       byte[] v=android.util.Base64.decode(reply.getString("Bytes"),android.util.Base64.NO_WRAP);
       if(v.length<1||v.length>len)throw new IOException("length");
       System.arraycopy(v,0,b,start,v.length);offset+=v.length;

       
       return v.length;
      }catch(Exception e){if(attempt==2)throw new IOException(e);}
     }
     throw new IOException();
    }
   };
   return save(c,pair,o,bt);
  }
  transfer=Lang.t("Проверяю соединение с ПК по Wi-Fi");
  final String pin=o.getString("Pin");int port=o.getInt("Port");boolean reverseOnly=PairStore.lan()&&o.optBoolean("LANOnly")&&o.optBoolean("ReverseOnly");if((reverseOnly?port!=0:port<1)||port>65535)throw new IllegalArgumentException();
  SSLContext ssl=SSLContext.getInstance("TLS");
  ssl.init(null,new TrustManager[]{new X509TrustManager(){
   public void checkClientTrusted(X509Certificate[] x,String a)throws java.security.cert.CertificateException{throw new java.security.cert.CertificateException();}
   public void checkServerTrusted(X509Certificate[] x,String a)throws java.security.cert.CertificateException{try{if(x.length==0||!pin.equals(hex(MessageDigest.getInstance("SHA-256").digest(x[0].getPublicKey().getEncoded()))))throw new Exception();x[0].checkValidity();}catch(Exception e){throw new java.security.cert.CertificateException(e);}}
   public X509Certificate[] getAcceptedIssuers(){return new X509Certificate[0];}
  }},new SecureRandom());
  ConnectivityManager cm=c.getSystemService(ConnectivityManager.class);
  boolean viaDirect=!o.optString("DirectSSID").isEmpty();
  Network direct=viaDirect?Direct.get(o.getString("ID")):null;
  PeerGroup.Path peer=viaDirect?Direct.path(o.getString("ID")):null;
  if(viaDirect&&peer==null&&direct==null)throw new IOException("Direct lost");
  Network wifi=null;InetAddress address=null;
  if(o.optBoolean("LANOnly")&&!viaDirect){Upload.Path preferred=Upload.route(c,o,false,o.optString("ID"));if(preferred!=null){wifi=preferred.wifi;address=preferred.local;}}
  try{
   if(peer==null&&!o.optBoolean("LANOnly"))for(Network net:viaDirect?new Network[]{direct}:cm.getAllNetworks()){
    NetworkCapabilities caps=cm.getNetworkCapabilities(net);
    if(caps==null||!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)||!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN))continue;
    LinkProperties lp=cm.getLinkProperties(net);if(lp==null)continue;
    for(LinkAddress la:lp.getLinkAddresses())if(la.getAddress() instanceof Inet4Address&&la.getAddress().isSiteLocalAddress()){address=la.getAddress();wifi=net;break;}
    if(wifi!=null)break;
   }
  }catch(Exception ignored){}
  // Check that the PC gateway really belongs to this phone. A tethering
  // interface need not be returned as an upstream Wi-Fi Network.
  String laptop="";
  if(peer!=null){address=peer.local;laptop=peer.host.getHostAddress();}
  if(reverseOnly){String pc=LanLink.lastHost;if(LanLink.privateIP(pc))laptop=pc;}
  if(viaDirect&&peer==null&&wifi==null)throw new IOException("Direct address");
  if(!viaDirect&&!o.optBoolean("LANOnly"))for(String route:o.optString("WiFiRoutes").split(",")){
   String[] fields=route.split("=");
   if(fields.length!=2||!local(fields[0])||!local(fields[1])||fields[0].equals(fields[1]))continue;
   try{
    InetAddress gateway=InetAddress.getByName(fields[0]);
    try(ServerSocket test=new ServerSocket(0,1,gateway)){
     if(!test.getInetAddress().equals(gateway))continue;
    }
    address=gateway;laptop=fields[1];wifi=null;
    transfer=Lang.t("Ноутбук подключён через точку телефона");
    break;
   }catch(IOException|SecurityException ignored){}
  }
  if(address!=null){
   try(ServerSocket server=new ServerSocket(0,1,address)){
    server.setSoTimeout(laptop.isEmpty()?2800:4000);
    synchronized(DropInbox.class){listener=server;}
    Hotspot h=Hotspot.instance;if(h!=null)h.signal();
    transfer=peer!=null?Lang.t("P2P · жду ноутбук"):laptop.isEmpty()?Lang.t("Wi-Fi · жду подключения ноутбука"):Lang.t("Точка телефона · жду подключения ноутбука");
    try(Socket accepted=server.accept()){
     if(!laptop.isEmpty()&&!accepted.getInetAddress().getHostAddress().equals(laptop))throw new IOException("peer");
     server.close();
     return secureRead(c,pair,o,ssl,accepted);
    }
   }catch(IOException ex){if(cancelled.equals(o.optString("ID")))throw ex;}
   finally{synchronized(DropInbox.class){listener=null;}}
  }
  if(reverseOnly)throw new IOException("reverse Wi-Fi not connected");
  LinkedHashSet<String> ips=new LinkedHashSet<>(Arrays.asList(o.getString("Addresses").split(",")));
  if(wifi!=null){
   LinkProperties link=cm.getLinkProperties(wifi);
   if(link==null)throw new IOException("Direct lost");
   LinkedHashSet<String> peers=new LinkedHashSet<>();
   for(RouteInfo route:link.getRoutes()){
    InetAddress gateway=route.getGateway();
    if(viaDirect&&gateway instanceof Inet4Address&&gateway.isSiteLocalAddress())peers.add(gateway.getHostAddress());
    if(!route.hasGateway()&&!route.isDefaultRoute())for(String ip:ips)
     if(local(ip)&&route.matches(InetAddress.getByName(ip)))peers.add(ip);
   }
   ips=peers;
  }
  if(wifi==null&&laptop.isEmpty())throw new IOException("No local Wi-Fi");
  if(!laptop.isEmpty()){ips.clear();ips.add(laptop);}
  ArrayList<String> ordered=new ArrayList<>(ips);
  try{
   ArrayList<String> prefixes=new ArrayList<>();
   for(NetworkInterface nic:Collections.list(NetworkInterface.getNetworkInterfaces()))
    for(InetAddress addr:Collections.list(nic.getInetAddresses()))if(addr instanceof Inet4Address&&addr.isSiteLocalAddress()){String ip=addr.getHostAddress();prefixes.add(ip.substring(0,ip.lastIndexOf('.')+1));}
   Collections.sort(ordered,(a,b)->Integer.compare(rank(a,prefixes),rank(b,prefixes)));
  }catch(Exception ignored){}
  if(!laptop.isEmpty()){ordered.remove(laptop);ordered.add(0,laptop);}
  long began=SystemClock.elapsedRealtime();
  for(String ip:ordered){
   if(SystemClock.elapsedRealtime()-began>3500)break;
   if(!local(ip)||!paired(c,pair))continue;
   if(cancelled.equals(o.optString("ID")))throw new IOException("cancelled");
   // Try the system's permitted LAN route if the VPN refuses a Wi-Fi socket.
   // Never retry on the default network for a Direct-only destination.
   for(int attempt=0;attempt<(viaDirect||wifi==null?1:2);attempt++)try(Socket raw=new Socket()){
    if(ip.equals(laptop))raw.bind(new InetSocketAddress(address,0));else if(wifi!=null&&attempt==0)wifi.bindSocket(raw);
    raw.connect(new InetSocketAddress(ip,port),850);
    return secureRead(c,pair,o,ssl,raw);
   }catch(SecurityException blocked){transfer=Lang.t("Проверь доступ к локальной сети в VPN");}
    catch(IOException e){if(cancelled.equals(o.optString("ID")))throw e;}
  }
  transfer=Lang.t("Нет прямой связи по Wi-Fi · жду резервный канал");
  throw new IOException("Wi-Fi");
 }
 static Uri secureRead(Context c,String pair,JSONObject o,SSLContext ssl,Socket raw)throws Exception{
  synchronized(DropInbox.class){activeSocket=raw;}
  raw.setSoTimeout(3000);
  try(SSLSocket socket=(SSLSocket)ssl.getSocketFactory().createSocket(raw,raw.getInetAddress().getHostAddress(),raw.getPort(),true)){
   socket.setUseClientMode(true);socket.setEnabledProtocols(new String[]{"TLSv1.3"});socket.startHandshake();socket.setSoTimeout(12000);
   socket.getOutputStream().write(o.getString("Token").getBytes("US-ASCII"));socket.getOutputStream().flush();
   return save(c,pair,o,socket.getInputStream());
  }finally{synchronized(DropInbox.class){activeSocket=null;}}
 }
 static int rank(String ip,List<String> prefixes){for(String p:prefixes)if(ip.startsWith(p))return 0;return 1;}
 static Uri save(Context c,String pair,JSONObject o,InputStream in)throws Exception{
  Uri uri=null;
  try{
     if(o.getLong("Size")>Environment.getExternalStorageDirectory().getUsableSpace())throw new IllegalArgumentException("space");
     ContentValues cv=new ContentValues();cv.put(MediaStore.Downloads.DISPLAY_NAME,o.getString("Name"));cv.put(MediaStore.Downloads.MIME_TYPE,mime(o.getString("Name")));cv.put(MediaStore.Downloads.RELATIVE_PATH,"Download/PhoneBridge/");cv.put(MediaStore.Downloads.IS_PENDING,1);
     uri=c.getContentResolver().insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI,cv);if(uri==null)throw new IOException("storage");
     MessageDigest digest=MessageDigest.getInstance("SHA-256");long left=o.getLong("Size"),total=left;String key=o.getString("ID");
     TransferProgress sample=new TransferProgress();
     String prefix=o.optBoolean("Bluetooth")?"Bluetooth · ":"Wi-Fi · ";
     OutputStream target=c.getContentResolver().openOutputStream(uri,"w");
     if(target==null)throw new IOException("storage");
     try(OutputStream out=new BufferedOutputStream(target,128<<10)){
      byte[] buf=new byte[32768];
      while(left>0){
       if(cancelled.equals(key)||!paired(c,pair))throw new IOException("cancelled");
       int n=in.read(buf,0,(int)Math.min(left,buf.length));if(n<0)throw new EOFException();
       digest.update(buf,0,n);out.write(buf,0,n);left-=n;
       int pct=sample.sample(total-left,total,SystemClock.elapsedRealtime());
       if(pct>=0){CameraDrop.update(key,pct);transfer=prefix+pct+"%";}
      }
     }
     if(!o.getString("SHA256").equals(hex(digest.digest()))||!paired(c,pair))throw new IOException("integrity");
     if(cancelled.equals(o.getString("ID")))throw new IOException("cancelled");
     if(o.optBoolean("Confirm")){
      JSONObject confirmation=Link.exchange(pair.split("[|]"),new JSONObject().put("Commit",o.getString("ID")));
      if(confirmation==null||!o.getString("ID").equals(confirmation.optString("ID")))throw new IOException("cancelled");
     }
     cv.clear();cv.put(MediaStore.Downloads.IS_PENDING,0);if(c.getContentResolver().update(uri,cv,null,null)!=1)throw new IOException("publish");return uri;

  }catch(Exception e){if(uri!=null)try{c.getContentResolver().delete(uri,null,null);}catch(Exception ignored){}throw e;}
 }
 private static boolean autoOpen(SharedPreferences p){
  return p.getBoolean("automatic",false)&&p.getBoolean("handoff_auto",p.getBoolean("drop_open",true));
 }
 static String pairTag(String pair)throws Exception{
  return hex(MessageDigest.getInstance("SHA-256").digest(pair.getBytes(java.nio.charset.StandardCharsets.UTF_8)));
 }
 static synchronized void clearPending(Context c){
  c.getSharedPreferences("pb",0).edit().remove("pending_link_id").remove("pending_link_peer").apply();
 }
 static synchronized void openPending(Context c){
  if(!CameraDrop.awake(c))return;
  SharedPreferences p=c.getSharedPreferences("pb",0);
  String id=p.getString("pending_link_id","");
  if(id.isEmpty())return;
  String pair=PairStore.get();
  try{
   if(!autoOpen(p)||pair.isEmpty()||!pairTag(pair).equals(p.getString("pending_link_peer",""))){clearPending(c);return;}
  }catch(Exception e){clearPending(c);return;}
  JSONObject entry=find(c,id);
  if(entry==null||!"link".equals(entry.optString("Kind"))){clearPending(c);return;}
  String url=entry.optString("URL","");
  if(!validLink(url)){clearPending(c);return;}
  // A successful launch consumes this unread link, just like an explicit tap.
  // A failed launch leaves it pending and visible for a manual retry.
  if(openLink(c,entry))markViewed(c,id);
 }
 static void schedulePending(Context context){
  Context c=context.getApplicationContext();
  ui.postDelayed(()->{CameraDrop.refreshUnread(c,false);openPending(c);},240);
 }
 static synchronized void clearIfOpened(Context c,String id){
  if(id.equals(c.getSharedPreferences("pb",0).getString("pending_link_id","")))clearPending(c);
 }
 static void openLinkIfActive(Context c,JSONObject e){
  if(!"link".equals(e.optString("Kind")))return;
  ui.post(()->{
   CameraDrop.refreshUnread(c,true);
   schedulePending(c);
  });
 }
 static String videoTime(JSONObject entry){
  return VideoPosition.format(VideoPosition.parse(entry.opt("VideoTime")));
 }
 static void showVideoTime(Context c,JSONObject entry){
  String time=videoTime(entry);
  if(!time.isEmpty())android.widget.Toast.makeText(c,Lang.t("Продолжи видео с ")+time,android.widget.Toast.LENGTH_LONG).show();
 }
 static boolean openLink(Context c,JSONObject entry){
  if(!AppLinks.open(c,entry.optString("URL")))return false;
  showVideoTime(c,entry);
  return true;
 }
 static void open(Activity a,JSONObject e){
  try{
   Intent i=new Intent(Intent.ACTION_VIEW);
   if("link".equals(e.optString("Kind"))&&validLink(e.getString("URL"))){if(!openLink(a,e))android.widget.Toast.makeText(a,Lang.t("Не удалось открыть ссылку"),1).show();else markViewed(a,e.optString("ID"));return;}
   else if("file".equals(e.optString("Kind"))&&e.getString("URI").startsWith("content://media/"))i.setDataAndType(Uri.parse(e.getString("URI")),e.optString("Mime","application/octet-stream")).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
   else return;
   a.startActivity(i);markViewed(a,e.optString("ID"));
  }catch(Exception ex){android.widget.Toast.makeText(a,Lang.t("Нет приложения для открытия"),1).show();}
 }
}
