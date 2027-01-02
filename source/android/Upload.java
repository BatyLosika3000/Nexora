package local.phonebridge;

import android.app.*;
import android.content.*;
import android.content.res.AssetFileDescriptor;
import android.database.Cursor;
import android.net.*;
import android.os.*;
import android.provider.OpenableColumns;
import android.util.Base64;
import java.io.*;
import java.net.*;
import java.security.*;
import java.security.cert.X509Certificate;
import java.util.*;
import java.util.concurrent.*;
import java.util.concurrent.atomic.AtomicBoolean;
import javax.net.ssl.*;
import org.json.JSONObject;

// Only explicitly selected content URIs. No paths or broad storage permission.
final class Upload {
 static final ExecutorService worker=Executors.newSingleThreadExecutor();
 static final AtomicBoolean busy=new AtomicBoolean();
 static volatile String currentId="",status="";
 static volatile JSONObject offer;
 static volatile boolean cancelled;
 static volatile String batchId="";
 static volatile Socket active;
 static volatile ServerSocket reverse;
 static long lastUI;
 static boolean matches(String id){return !id.isEmpty()&&id.equals(currentId)&&!cancelled;}
 static void update(JSONObject r){
  if(!r.has("Drop"))return;
  try{
   JSONObject o=new JSONObject(r.optString("Drop"));
   if("upload".equals(o.optString("Kind"))&&matches(o.optString("ID")))offer=o;
  }catch(Exception ignored){}
 }
 static void cancel(){cancelled=true;Socket s=active;if(s!=null)try{s.close();}catch(Exception ignored){}ServerSocket listener=reverse;if(listener!=null)try{listener.close();}catch(Exception ignored){}}
 static void beacon(JSONObject b)throws Exception{
  String batch=batchId;if(!batch.isEmpty()&&!cancelled)b.put("UploadBatch",batch);
  ServerSocket listener=reverse;String id=currentId;
  if(matches(id)&&listener!=null&&!listener.isClosed())b.put("ReverseID",id).put("ReverseIP",listener.getInetAddress().getHostAddress()).put("ReversePort",listener.getLocalPort());
 }
 static void check(Context c,String pair)throws IOException{if(cancelled||!DropInbox.paired(c,pair))throw new IOException("cancelled");}
 static void report(TransferProgress sample,String id,long sent,long total,UploadSheet dialog,String channel,String name){
  int value=sample.sample(sent,total,SystemClock.elapsedRealtime());
  if(value<0)return;
  CameraDrop.update(id,value);
  progress(dialog,channel+" · "+name+" · "+value+"%");
 }
 static void progress(UploadSheet dialog,String text){
  status=text;
  long now=SystemClock.elapsedRealtime();if(now-lastUI<250)return;lastUI=now;
  ClipboardBridge.ui.post(()->{if(dialog.isShowing())dialog.setMessage(text);});
 }
 static String name(Context c,Uri uri){
  String name="file";
  try(Cursor cur=c.getContentResolver().query(uri,new String[]{OpenableColumns.DISPLAY_NAME},null,null,null)){
   if(cur!=null&&cur.moveToFirst()&&!cur.isNull(0))name=cur.getString(0);
  }catch(Exception ignored){}
  name=name.replaceAll("[\\\\/\\p{Cntrl}]","_").trim();
  if(name.isEmpty()||".".equals(name)||"..".equals(name))name="file";
  // Bound metadata bytes without imposing any limit on the file itself.
  while(name.getBytes(java.nio.charset.StandardCharsets.UTF_8).length>550)name=name.substring(0,name.offsetByCodePoints(name.length(),-1));
  return name;
 }
 static UploadSource prepare(Context c,String pair,Uri uri,UploadSheet dialog,String name)throws Exception{
  AssetFileDescriptor asset=c.getContentResolver().openAssetFileDescriptor(uri,"r");
  if(asset==null)throw new IOException(Lang.t("Нет доступа к файлу"));
  FileInputStream in;
  long full=-1;
  try{
   // Declared slices may share a larger underlying file, even at offset zero.
   if(asset.getStartOffset()==0&&asset.getDeclaredLength()==AssetFileDescriptor.UNKNOWN_LENGTH)
    full=asset.getParcelFileDescriptor().getStatSize();
   in=asset.createInputStream(); // owns and closes the descriptor
  }catch(Exception e){asset.close();throw e;}
  return UploadSource.prepare(c.getCacheDir(),in,full,new UploadSource.Observer(){
   long lastMiB;
   @Override public void check(long bytes)throws IOException{
    Upload.check(c,pair);
    long mib=bytes>>>20;
    if(mib!=lastMiB&&SystemClock.elapsedRealtime()-lastUI>=250){
     lastMiB=mib;progress(dialog,Lang.t("Подготовка · ")+name+" · "+mib+Lang.t(" МиБ"));
    }
   }
  });
 }
 static String resolve(Context c,String pair,String id)throws Exception{
  for(int n=0;n<3;n++){
   check(c,pair);
   if(n!=0)Thread.sleep(350L*n);
   try{
    JSONObject r=exchange(pair,new JSONObject().put("UploadQuery",id));
    if(r==null||!id.equals(r.optString("ID")))return "";
    String state=r.optString("Status");
    if(!"pending".equals(state))return state;
   }catch(Exception ignored){}
  }
  return "";
 }
 static void send(Activity a,ArrayList<Uri> uris){
  send(a,uris,false);}
 static void send(Activity a,ArrayList<Uri> uris,boolean photo){
  String pair=PairStore.get();
  if(!DropInbox.paired(a,pair)||Hotspot.instance==null){android.widget.Toast.makeText(a,Lang.t("Подключи Nexora к ПК"),1).show();if(!photo)a.finish();return;}
  if(uris.isEmpty()||!busy.compareAndSet(false,true)){android.widget.Toast.makeText(a,Lang.t("Уже идёт передача или нет файлов"),1).show();if(!photo)a.finish();return;}
  cancelled=false;batchId=uris.size()>1?UUID.randomUUID().toString().replace("-",""):"";status=Lang.t("Подготовка");lastUI=0;
  UploadSheet dialog=new UploadSheet(a,uris,false,()->{},Upload::cancel);
  dialog.show();
  Context c=a.getApplicationContext();
  worker.execute(()->{
   int sent=0;String error="";PowerManager.WakeLock wake=null;
   final Handler main=ClipboardBridge.ui;
   Runnable renewal=null;
   try{
    wake=c.getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"PhoneBridge:Upload");
    wake.setReferenceCounted(false);wake.acquire(150000);
    final PowerManager.WakeLock hold=wake;
    renewal=new Runnable(){public void run(){synchronized(hold){if(hold.isHeld()){hold.acquire(150000);main.postDelayed(this,90000);}}}};
    main.postDelayed(renewal,90000);
    for(Uri uri:uris){
     check(c,pair);
     String fileName=name(c,uri);
     if(!"content".equals(uri.getScheme()))throw new IOException(Lang.t("Выбери файл в проводнике"));
     progress(dialog,Lang.t("Подготовка · ")+fileName);
     try(UploadSource file=prepare(c,pair,uri,dialog,fileName)){
      long size=file.size;
      for(int pass=0;pass<2;pass++){
       check(c,pair);
       String id=UUID.randomUUID().toString().replace("-","");
       boolean delivered=false;
       try{
        Hotspot h=Hotspot.instance;if(h==null)throw new IOException(Lang.t("Нет связи"));
        currentId=id;offer=null;h.signal();
        JSONObject details=new JSONObject().put("ID",id).put("Name",fileName).put("ClipPhoto",photo)
         .put("BatchID",batchId).put("Size",size).put("SHA256",file.sha256).put("Session",h.session);
        WifiPresence.write(c,details);
        JSONObject req=new JSONObject().put("Upload",details);
        JSONObject r=null;
        for(int attempt=0;attempt<3;attempt++){
         check(c,pair);try{r=exchange(pair,req);}catch(Exception e){if(attempt==2)throw e;}
         if(r!=null&&!"offline".equals(r.optString("Status")))break;
         Thread.sleep(800);
        }
        if(r==null||!id.equals(r.optString("ID")))throw new IOException(Lang.t("ПК не поддерживает приём файлов"));
        if("ok".equals(r.optString("Status"))){delivered=true;sent++;break;}
        if(!"ready".equals(r.optString("Status")))throw new IOException(Lang.t("ПК не готов: ")+r.optString("Status"));
        JSONObject first=new JSONObject(r.getString("Offer"));if(offer==null)offer=first;
        CameraDrop.start(c,id,first.optBoolean("Bluetooth")?"bluetooth":"wifi");
        if(first.optBoolean("Bluetooth"))sendBluetooth(c,pair,file,size,id,dialog,fileName,TransferProgress.chunkBytes(r.optInt("ChunkBytes")));
        else sendWifi(c,pair,file,size,id,dialog,fileName);
        delivered=true;sent++;
        break;
       }catch(TransferInterrupted failure){
        // Retry only if the PC confirms that the incomplete copy was discarded.
        // Never repeat an upload on an unknown result or a lost final ACK.
        String result=resolve(c,pair,id);
        if("ok".equals(result)){delivered=true;sent++;break;}
        if(!TransferProgress.retry(pass,result))throw failure;
        progress(dialog,Lang.t("Повторное подключение по Wi-Fi"));
       }finally{
        if(!delivered&&matchesOrCancelled(id))try{exchange(pair,new JSONObject().put("UploadCancel",id));}catch(Exception ignored){}
        CameraDrop.dismiss(id);offer=null;currentId="";active=null;
        Hotspot now=Hotspot.instance;if(now!=null)now.signal();
       }
      }
     }
    }
   }catch(Exception e){error=cancelled?Lang.t("Передача отменена"):e instanceof IOException&&e.getMessage()!=null?e.getMessage():Lang.t("Не удалось передать файл");}
   finally{
    if(wake!=null)synchronized(wake){if(renewal!=null)main.removeCallbacks(renewal);if(wake.isHeld())wake.release();}
    offer=null;currentId="";active=null;batchId="";status="";busy.set(false);Hotspot end=Hotspot.instance;if(end!=null)end.signal();
    final String message=error.isEmpty()?Lang.t("Получено компьютером · ")+sent+Lang.t(" файл(ов)"):error+(sent>0?Lang.t(" · получено ")+sent:"");
    final boolean success=error.isEmpty();
    main.post(()->{if(dialog.isShowing()&&!a.isFinishing())dialog.result(success,message);else if(!photo&&!a.isFinishing())a.finish();});
   }
  });
 }
 static boolean matchesOrCancelled(String id){return id.equals(currentId);}
 static JSONObject exchange(String pair,JSONObject q)throws Exception{return Link.exchange(pair.split("[|]"),q);}
 static boolean completed(String pair,String id){try{JSONObject r=exchange(pair,new JSONObject().put("UploadQuery",id));return r!=null&&"ok".equals(r.optString("Status"));}catch(Exception e){return false;}}
 static void sendBluetooth(Context c,String pair,UploadSource file,long size,String id,UploadSheet dialog,String name,int block)throws Exception{
  long offset=0;
  TransferProgress sample=new TransferProgress();
  try(InputStream in=file.open()){
   byte[] buf=new byte[block];
   int flags=Base64.NO_WRAP|(block==TransferProgress.MAX?Base64.URL_SAFE:0);
   int n;while((n=in.read(buf))!=-1){
    check(c,pair);if(n==0)continue;
    JSONObject q=new JSONObject().put("UploadChunk",new JSONObject().put("ID",id).put("Offset",offset).put("Data",Base64.encodeToString(buf,0,n,flags)));
    JSONObject r=null;
    for(int tries=0;tries<2;tries++){try{r=exchange(pair,q);break;}catch(Exception e){if(tries==1)throw e;}}
    if(r==null||!id.equals(r.optString("ID"))||!"ok".equals(r.optString("Status"))||r.optLong("Offset")!=offset+n)throw new IOException(Lang.t("Ошибка Bluetooth"));
    offset+=n;report(sample,id,offset,size,dialog,"Bluetooth",name);
   }
  }
  check(c,pair);
  try{JSONObject r=exchange(pair,new JSONObject().put("UploadFinish",id));if(r!=null&&"ok".equals(r.optString("Status")))return;}catch(Exception ignored){}
  if(!completed(pair,id))throw new IOException(Lang.t("ПК не подтвердил сохранение"));
 }
 static SSLContext ssl(String pin)throws Exception{
  SSLContext ssl=SSLContext.getInstance("TLS");
  ssl.init(null,new TrustManager[]{new X509TrustManager(){
   public void checkClientTrusted(X509Certificate[] x,String a)throws java.security.cert.CertificateException{throw new java.security.cert.CertificateException();}
   public void checkServerTrusted(X509Certificate[] x,String a)throws java.security.cert.CertificateException{
    try{if(x.length==0||!pin.equals(DropInbox.hex(MessageDigest.getInstance("SHA-256").digest(x[0].getPublicKey().getEncoded()))))throw new Exception();x[0].checkValidity();}
    catch(Exception e){throw new java.security.cert.CertificateException(e);}
   }
   public X509Certificate[] getAcceptedIssuers(){return new X509Certificate[0];}
  }},new SecureRandom());
  return ssl;
 }
 static final class Path {
  final Network wifi;final InetAddress local;final String host;
  Path(Network wifi,InetAddress local,String host){this.wifi=wifi;this.local=local;this.host=host;}
 }
 static Path route(Context c,JSONObject o,boolean direct,String id)throws Exception{
  if(PairStore.lan()&&o.optBoolean("LANOnly")&&o.optBoolean("ReverseOnly")){
   LanLink.Endpoint endpoint=LanLink.endpoint;String host=LanLink.lastHost;
   if(endpoint==null||endpoint.closed||!LanLink.privateIP(host)||!endpoint.path.contains(InetAddress.getByName(host)))return null;
   return new Path(endpoint.path.net,endpoint.path.local,host);
  }
  PeerGroup.Path peer=direct?Direct.path(id):null;
  if(peer!=null)return new Path(null,peer.local,peer.host.getHostAddress());
  ConnectivityManager cm=c.getSystemService(ConnectivityManager.class);
  if(!direct&&!o.optBoolean("LANOnly"))for(String spec:o.optString("WiFiRoutes").split(",")){
   String[] fields=spec.split("=");
   if(fields.length!=2||!DropInbox.local(fields[0])||!DropInbox.local(fields[1])||fields[0].equals(fields[1]))continue;
   InetAddress gateway=InetAddress.getByName(fields[0]);
   // Check ownership locally; never probe an unrelated network.
   try(ServerSocket test=new ServerSocket(0,1,gateway)){
    if(test.getInetAddress().equals(gateway))return new Path(null,gateway,fields[1]);
   }catch(IOException|SecurityException ignored){}
  }
  Network selected=direct?Direct.get(id):null;
  if(direct&&selected==null)return null;
  Path fallback=null;
  for(Network n:direct?new Network[]{selected}:cm.getAllNetworks()){
   NetworkCapabilities caps=cm.getNetworkCapabilities(n);
   if(caps==null||!caps.hasTransport(NetworkCapabilities.TRANSPORT_WIFI)||!caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN))continue;
   LinkProperties lp=cm.getLinkProperties(n);if(lp==null)continue;
   for(LinkAddress la:lp.getLinkAddresses())if(la.getAddress() instanceof Inet4Address&&la.getAddress().isSiteLocalAddress()){
    Path path=new Path(n,la.getAddress(),"");
    if(direct)return path;
    for(String ip:o.optString("Addresses").split(","))if(DropInbox.local(ip))for(RouteInfo r:lp.getRoutes())
     if(!r.hasGateway()&&!r.isDefaultRoute()&&r.matches(InetAddress.getByName(ip)))return path;
    if(fallback==null)fallback=path;
   }
  }
  return o.optBoolean("LANOnly")?null:fallback;
 }
 static ArrayList<String> candidates(Context c,JSONObject o,Path path,boolean direct)throws Exception{
  LinkedHashSet<String> ips=new LinkedHashSet<>();
  if(!path.host.isEmpty())ips.add(path.host);
  else if(path.wifi!=null){
   LinkProperties lp=c.getSystemService(ConnectivityManager.class).getLinkProperties(path.wifi);
   if(lp==null)return new ArrayList<>();
   for(RouteInfo route:lp.getRoutes()){
    InetAddress gateway=route.getGateway();
    if(direct&&gateway instanceof Inet4Address&&gateway.isSiteLocalAddress())ips.add(gateway.getHostAddress());
    if(!route.isDefaultRoute()&&!route.hasGateway())for(String ip:o.optString("Addresses").split(","))
     if(DropInbox.local(ip)&&route.matches(InetAddress.getByName(ip)))ips.add(ip);
   }
  }
  return new ArrayList<>(ips);
 }
 static void sendSecure(Context c,String pair,UploadSource file,long size,String id,UploadSheet dialog,String name,SSLContext ssl,Socket raw,String token,String channel)throws Exception{
  active=raw;raw.setSoTimeout(3500);raw.setTcpNoDelay(true);
  boolean authenticated=false;
  try(SSLSocket tls=(SSLSocket)ssl.getSocketFactory().createSocket(raw,raw.getInetAddress().getHostAddress(),raw.getPort(),true)){
   active=tls;tls.setUseClientMode(true);tls.setEnabledProtocols(new String[]{"TLSv1.3"});tls.startHandshake();
   OutputStream out=tls.getOutputStream();out.write(token.getBytes("US-ASCII"));out.flush();
   if(tls.getInputStream().read()!=1)throw new IOException(Lang.t("Токен отклонён"));
   authenticated=true;tls.setSoTimeout(35000);
   try(InputStream in=file.open()){
    int length;byte[] buf=new byte[128<<10];long sent=0;
    TransferProgress sample=new TransferProgress();
    while((length=in.read(buf))!=-1){check(c,pair);if(length==0)continue;out.write(buf,0,length);sent+=length;report(sample,id,sent,size,dialog,channel,name);}
    out.flush();
   }
   if(tls.getInputStream().read()!=1)throw new IOException(Lang.t("ПК не подтвердил сохранение"));
  }catch(Exception e){
   if(authenticated)throw new TransferInterrupted();
   throw e;
  }finally{active=null;}
 }
 static final class TransferInterrupted extends IOException {TransferInterrupted(){super(Lang.t("Обрыв передачи по Wi-Fi"));}}
 static void sendWifi(Context c,String pair,UploadSource file,long size,String id,UploadSheet dialog,String name)throws Exception{
  long deadline=SystemClock.elapsedRealtime()+115000;
  long nextStatus=0;
  String currentPin="";SSLContext ssl=null;
  while(SystemClock.elapsedRealtime()<deadline){
   check(c,pair);JSONObject o=offer;
   if(o==null){Thread.sleep(250);continue;}
   String pin=o.optString("Pin"),token=o.optString("Token");int port=o.optInt("Port");
   boolean reverseOnly=PairStore.lan()&&o.optBoolean("LANOnly")&&o.optBoolean("ReverseOnly");
   if(!pin.matches("[a-f0-9]{64}")||!token.matches("[a-f0-9]{64}")||(reverseOnly?port!=0:port<1)||port>65535)throw new IOException(Lang.t("Неверные параметры ПК"));
   boolean direct=!o.optString("DirectSSID").isEmpty();
   if(o.optBoolean("LANOnly")&&SystemClock.elapsedRealtime()>=nextStatus){
    nextStatus=SystemClock.elapsedRealtime()+3000;
    JSONObject reply=null;
    try{reply=exchange(pair,new JSONObject().put("UploadQuery",id));}catch(Exception ignored){}
    if(reply!=null){String result=reply.optString("Status");if("ok".equals(result))return;
     if(!"ready".equals(result)&&!"pending".equals(result)&&!"".equals(result))throw new IOException(Lang.t("Общий Wi-Fi недоступен. Проверь изоляцию клиентов и брандмауэр ПК."));}
   }
   Path path=route(c,o,direct,id);
   if(path==null){progress(dialog,direct?Lang.t("Wi-Fi Direct · ожидаю подключения"):Lang.t("Подключение по Wi-Fi · ожидаю локальную сеть"));Thread.sleep(500);continue;}
   String channel=direct?"Wi-Fi Direct":"Wi-Fi";
   if(ssl==null||!pin.equals(currentPin)){ssl=ssl(pin);currentPin=pin;}
   // Like PC→phone: first give the paired PC an authenticated reverse endpoint.
   // The TLS client is still Android; the PC's pinned certificate is unchanged.
   if(o.optBoolean("ReverseUpload")){
    progress(dialog,channel+Lang.t(" · ожидаю подключения ПК"));
    try(ServerSocket server=new ServerSocket(0,1,path.local)){
     reverse=server;server.setSoTimeout(2800);
     Hotspot h=Hotspot.instance;if(h!=null)h.signal(true);
     try(Socket raw=server.accept()){
      check(c,pair);
      if(!raw.getInetAddress().isSiteLocalAddress()||(reverseOnly&&!raw.getInetAddress().getHostAddress().equals(LanLink.lastHost))||(!path.host.isEmpty()&&!raw.getInetAddress().getHostAddress().equals(path.host)))throw new IOException("peer");
      server.close();reverse=null;
      sendSecure(c,pair,file,size,id,dialog,name,ssl,raw,token,channel);return;
     }
    }catch(TransferInterrupted e){throw e;}
     catch(Exception e){check(c,pair);}
    finally{reverse=null;}
   }
   if(reverseOnly){Thread.sleep(250);continue;}
   JSONObject newest=offer;
   if(newest==null||direct!=!newest.optString("DirectSSID").isEmpty()||!o.optString("DirectLease").equals(newest.optString("DirectLease")))continue;
   progress(dialog,channel+Lang.t(" · подключаюсь к ПК"));
   int count=0;
   for(String ip:candidates(c,o,path,direct)){
    if(count++>=12)break;
    check(c,pair);
    try(Socket raw=new Socket()){
     active=raw;
     if(path.wifi!=null)path.wifi.bindSocket(raw);
     else raw.bind(new InetSocketAddress(path.local,0));
     raw.connect(new InetSocketAddress(ip,port),850);
     sendSecure(c,pair,file,size,id,dialog,name,ssl,raw,token,channel);return;
    }catch(TransferInterrupted e){throw e;}
     catch(Exception e){check(c,pair);}
    finally{active=null;}
   }
   Thread.sleep(800);
  }
  if(completed(pair,id))return;
  throw new IOException(Lang.t("Не удалось соединиться по Wi-Fi. Проверь общую сеть и брандмауэр ПК."));
 }
}
