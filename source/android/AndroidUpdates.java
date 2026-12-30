package local.phonebridge;

import android.app.*;
import android.content.*;
import android.content.pm.*;
import android.net.Uri;
import android.os.*;
import android.provider.Settings;
import android.view.View;
import android.widget.*;
import java.util.Arrays;
import java.util.concurrent.*;
import java.util.concurrent.atomic.*;
import java.net.*;
import javax.net.ssl.HttpsURLConnection;
import java.io.*;
import java.security.MessageDigest;
import org.json.*;
import static local.phonebridge.DockStyle.tr;

final class AndroidUpdates{
 static final long INTERVAL=UpdatePolicy.INTERVAL;
 static final String REPO="BatyLosika3000/Nexora",API="https://api.github.com/repos/"+REPO;
 static final String RELEASES="https://github.com/"+REPO+"/releases";
 static final long REPO_ID=1514643169;
 static final ExecutorService worker=Executors.newSingleThreadExecutor();
 static final AtomicBoolean busy=new AtomicBoolean();
 static final Handler ui=new Handler(Looper.getMainLooper());
 static volatile String status="",later="",pending="";
 static void beginAttempt(){
  Personal.prefs.edit().putLong("last_release_attempt",System.currentTimeMillis()).putBoolean("release_in_progress",true).remove("release_issue").apply();
 }
 static void endAttempt(){
  Personal.prefs.edit().remove("release_in_progress").apply();
 }
 static boolean automaticDue(){
  return UpdatePolicy.due(System.currentTimeMillis(),Personal.prefs.getLong("last_release",0),Personal.prefs.getLong("last_release_attempt",0));
 }
 static boolean automatic(){return Personal.prefs.getBoolean("check_releases",true);}
 static PackageInfo installed(Context c)throws Exception{return c.getPackageManager().getPackageInfo(c.getPackageName(),PackageManager.GET_SIGNING_CERTIFICATES);}
 static final class Offer{
  final ReleaseVersion version;
  final long id,size;
  final String sha,url;
  Offer(ReleaseVersion v,String tag,JSONObject a)throws Exception{
   version=v;id=a.getLong("id");size=a.getLong("size");
   String digest=a.optString("digest");
   if(!digest.matches("sha256:[a-f0-9]{64}")||size<1||size>128L*1024*1024||id<=0)throw new SecurityException();
   sha=digest.substring(7);
   url=UpdatePolicy.assetURL(RELEASES,API,v,tag,a.optString("browser_download_url",""),id);
  }
 }
 static HttpsURLConnection get(String path,boolean binary)throws Exception{
  return getURL(API+path,binary);
 }
 static final class HttpFailure extends IOException {
  final int code;final boolean rate;
  HttpFailure(int c,String remaining){super("GitHub HTTP "+c);code=c;rate=UpdatePolicy.rateLimited(c,remaining);}
 }
 static HttpsURLConnection getURL(String address,boolean binary)throws Exception{
  URL url=new URL(address);
  for(int n=0;n<5;n++){
   if(!"https".equals(url.getProtocol())||url.getPort()!=-1||url.getUserInfo()!=null||!ReleaseVersion.safeHost(url.getHost()))throw new SecurityException();
   HttpsURLConnection h=(HttpsURLConnection)url.openConnection();
   h.setInstanceFollowRedirects(false);h.setUseCaches(false);h.setConnectTimeout(12000);h.setReadTimeout(18000);
   h.setRequestProperty("User-Agent","Nexora-Android");h.setRequestProperty("X-GitHub-Api-Version","2022-11-28");h.setRequestProperty("Accept",binary?"application/octet-stream":"application/vnd.github+json");
   h.setRequestProperty("Accept-Encoding","identity");
   try{
    int code=h.getResponseCode();
    if(code==200)return h;
    if(code!=301&&code!=302&&code!=307&&code!=308&&code!=303)throw new HttpFailure(code,h.getHeaderField("X-RateLimit-Remaining"));
    String location=h.getHeaderField("Location");if(location==null)throw new IOException("Missing redirect");
    url=new URL(url,location);
   }catch(Exception e){h.disconnect();throw e;}
   h.disconnect();
  }
  throw new IOException();
 }
 static String json(String path)throws Exception{
  HttpsURLConnection h=get(path,false);
  try(InputStream in=h.getInputStream();ByteArrayOutputStream out=new ByteArrayOutputStream()){
   byte[] buf=new byte[16384];int n;
   while((n=in.read(buf))!=-1){if(out.size()+n>4194304)throw new IOException();out.write(buf,0,n);}
   return out.toString("UTF-8");
  }finally{h.disconnect();}
 }
 static Offer find(Context c)throws Exception{
  JSONObject repo=new JSONObject(json(""));
  if(repo.getLong("id")!=REPO_ID||!REPO.equalsIgnoreCase(repo.getString("full_name")))throw new SecurityException();
  JSONArray list=new JSONArray(json("/releases?per_page=30"));
  ReleaseVersion base=ReleaseVersion.parse(c.getPackageManager().getPackageInfo(c.getPackageName(),0).versionName);
  if(base==null)throw new SecurityException();
  Offer best=null;
  for(int i=0;i<list.length();i++){
   JSONObject r=list.getJSONObject(i);
   ReleaseVersion v=ReleaseVersion.parse(r.optString("tag_name"));
   if(!base.accepts(v,r.optBoolean("prerelease"),r.optBoolean("draft"))||best!=null&&v.compareTo(best.version)<=0)continue;
   JSONArray assets=r.getJSONArray("assets");
   for(int j=0;j<assets.length();j++){
    JSONObject a=assets.getJSONObject(j);
    if(v.apk().equals(a.optString("name"))&&"uploaded".equals(a.optString("state")))best=new Offer(v,r.getString("tag_name"),a);
   }
  }
  return best;
 }
 static void download(Context c,Offer o)throws Exception{
  File tmp=File.createTempFile("update-",".apk",c.getCacheDir());
  try{
   MessageDigest hash=MessageDigest.getInstance("SHA-256");
   HttpsURLConnection h=getURL(o.url,true);
   long total=0,start=SystemClock.elapsedRealtime();
   try(InputStream in=h.getInputStream();FileOutputStream out=new FileOutputStream(tmp)){
    byte[] buf=new byte[32768];int n;
    while((n=in.read(buf))!=-1){
     total+=n;if(total>o.size||SystemClock.elapsedRealtime()-start>180000)throw new IOException();
     out.write(buf,0,n);hash.update(buf,0,n);status=tr("Загрузка · ","Downloading · ")+(100*total/o.size)+"%";
    }
    out.getFD().sync();
   }finally{h.disconnect();}
   if(total!=o.size||!DropInbox.hex(hash.digest()).equals(o.sha))throw new SecurityException();
   PackageInfo old=installed(c),next=c.getPackageManager().getPackageArchiveInfo(tmp.getPath(),PackageManager.GET_SIGNING_CERTIFICATES);
   if(next==null||!old.packageName.equals(next.packageName)||!o.version.name.equals(next.versionName)||next.getLongVersionCode()<=old.getLongVersionCode()
     ||old.signingInfo==null||next.signingInfo==null||old.signingInfo.getApkContentsSigners().length!=1
     ||!Arrays.equals(old.signingInfo.getApkContentsSigners(),next.signingInfo.getApkContentsSigners()))throw new SecurityException();
   Personal.prefs.edit().remove("apk_ready").commit();
   if(!tmp.renameTo(UpdateFile.target(c)))throw new IOException();
   if(!Personal.prefs.edit().putString("apk_ready",o.sha).commit())throw new IOException();
  }finally{tmp.delete();}
 }
 static boolean launchWorker(Runnable task){
  try{worker.execute(task);return true;}
  catch(RuntimeException|LinkageError e){error(e);busy.set(false);return false;}
 }
 static boolean check(Context context,boolean manual,Runnable finish){
  Context c=context.getApplicationContext();
  if(!busy.compareAndSet(false,true))return false;
  status=tr("Проверяем GitHub…","Checking GitHub…");
  beginAttempt();
  boolean launched=launchWorker(()->{
   try{
    Offer o=find(c);
    if(manual||automatic()){
     Personal.prefs.edit().putLong("last_release",System.currentTimeMillis()).putString("available_release",o==null?"":o.version.name).apply();
     status=o==null?tr("Установлена последняя версия","Up to date"):"";
     if(manual)later="";
    }else status="";
   }catch(Exception|LinkageError e){
    Personal.prefs.edit().remove("available_release").apply();
    error(e);
   }finally{
    endAttempt();
    busy.set(false);
    ui.post(()->{
     if(finish!=null)try{finish.run();}catch(RuntimeException e){android.util.Log.w("NexoraUpdate","Job callback",e);}
     renderActive();
    });
   }
  });
  if(!launched){endAttempt();Personal.prefs.edit().remove("available_release").apply();}
  if(Looper.myLooper()==Looper.getMainLooper())renderActive();else ui.post(AndroidUpdates::renderActive);
  return launched;
 }
 static void error(Throwable e){
  android.util.Log.w("NexoraUpdate","Updater failed",e);
  if(e instanceof SecurityException||e instanceof JSONException)status=tr("Проверка релиза не пройдена. Установка отменена.","Release verification failed. Installation stopped.");
  else if(e instanceof HttpFailure){HttpFailure f=(HttpFailure)e;status=f.rate?tr("Лимит запросов GitHub исчерпан. Повтори позже.","GitHub rate limit reached. Try later."):"GitHub HTTP "+f.code;}
  else if(e instanceof java.net.UnknownHostException)status=tr("Не удалось найти api.github.com. Проверь DNS.","Cannot resolve api.github.com. Check DNS.");
  else if(e instanceof java.net.SocketTimeoutException)status=tr("GitHub не ответил вовремя.","GitHub did not respond in time.");
  else if(e instanceof javax.net.ssl.SSLException)status=tr("Ошибка TLS GitHub. Проверь дату и время.","GitHub TLS error. Check date and time.");
  else if(e instanceof java.io.IOException)status=tr("Нет соединения с GitHub. Проверь интернет, VPN или прокси.","Cannot connect to GitHub. Check internet, VPN or proxy.");
  else status=tr("Ошибка проверки обновлений · ","Update check failed · ")+e.getClass().getSimpleName();
  try{Personal.prefs.edit().putString("release_issue",status).apply();}catch(RuntimeException ignored){}
 }
 static void renderActive(){Main a=Main.active;if(a!=null)render(a);}
 static String offered(Main a){
  String v=Personal.prefs.getString("available_release","");
  return !v.isEmpty()&&a.clientVersion!=null&&a.clientVersion.accepts(ReleaseVersion.parse(v),false,false)?v:"";
 }
 static boolean transferring(){synchronized(DropInbox.class){return Upload.busy.get()||!DropInbox.running.isEmpty();}}
 static void install(Main a,String version){
  if(busy.get()||version.isEmpty()||!version.equals(offered(a)))return;
  if(transferring()){status=tr("Дождись завершения передачи.","Wait for the transfer to finish.");render(a);return;}
  if(!a.getPackageManager().canRequestPackageInstalls()){
   pending=version;
   try{a.startActivity(new Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,Uri.parse("package:"+a.getPackageName())));}
   catch(Exception e){pending="";status=tr("Разреши установку для Nexora в настройках Android.","Allow installs from Nexora in Android settings.");render(a);}
   return;
  }
  if(!busy.compareAndSet(false,true))return;
  Context c=a.getApplicationContext();status=tr("Проверяем релиз…","Checking release…");render(a);
  boolean launched=launchWorker(()->{
   try{
    Offer o=find(c);if(o==null||!o.version.name.equals(version))throw new SecurityException();
    download(c,o);
    ui.post(()->{
     Main m=Main.active;
     if(m==null||transferring()){status=tr("Повтори установку в Nexora после завершения передачи.","Retry in Nexora after transfers finish.");return;}
     Intent i=new Intent(Intent.ACTION_VIEW).setDataAndType(UpdateFile.location(o.sha),UpdateFile.TYPE).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
     try{status=tr("Подтверди установку в Android.","Confirm installation in Android.");m.startActivity(i);}
     catch(Exception e){status=tr("Не удалось открыть установщик Android.","Unable to open Android installer.");}
    });
   }catch(Exception|LinkageError e){error(e);}
   finally{ui.post(()->{busy.set(false);renderActive();});}
  });
  if(!launched)render(a);
 }
 static void controls(Main a,LinearLayout box){
  try{a.clientVersion=ReleaseVersion.parse(a.getPackageManager().getPackageInfo(a.getPackageName(),0).versionName);}catch(Exception ignored){}
  a.updateStatus=a.ui.text(box,"",14,a.ui.MUTED);
  a.installUpdate=a.ui.action(box,"",true,v->install(a,offered(a)));
  CheckBox auto=new CheckBox(a);auto.setText(tr("Автопроверка на GitHub","Check GitHub automatically"));auto.setChecked(automatic());a.ui.toggle(auto);box.addView(auto);
  auto.setOnCheckedChangeListener((v,on)->{Personal.prefs.edit().putBoolean("check_releases",on).apply();UpdateJob.schedule(a,on);if(on)check(a,false,null);});
  a.checkUpdate=a.ui.action(box,tr("Проверить обновления","Check for updates"),false,v->{
   try{check(a,true,null);}catch(RuntimeException|LinkageError e){busy.set(false);error(e);render(a);}
  });
  a.ui.action(box,tr("Открыть GitHub Releases","Open GitHub Releases"),false,v->{
   try{a.startActivity(new Intent(Intent.ACTION_VIEW,Uri.parse(RELEASES)));}
   catch(RuntimeException e){status=tr("Не удалось открыть браузер.","Unable to open browser.");render(a);}
  });
  render(a);
 }
 static void render(Main a){
  if(a==null||a.isFinishing()||a.isDestroyed()||a.updateStatus==null||a.installUpdate==null||a.checkUpdate==null||a.updateHome==null)return;
  try{renderControls(a);}
  catch(RuntimeException|LinkageError e){error(e);android.util.Log.w("NexoraUpdate","Unable to render update controls",e);}
 }
 static void renderControls(Main a){
  String v=offered(a);boolean has=!v.isEmpty();
  String msg=status.isEmpty()?(has?tr("Доступна версия ","Available version ")+v:"GitHub Releases"):status;
  Main.setIfChanged(a.updateStatus,msg);
  a.installUpdate.setVisibility(has?View.VISIBLE:View.GONE);a.installUpdate.setEnabled(!busy.get());
  Main.setIfChanged(a.installUpdate,tr("Обновить до ","Update to ")+v);a.checkUpdate.setEnabled(!busy.get());
  a.updateHome.setVisibility(has&&!v.equals(later)?View.VISIBLE:View.GONE);
  Main.setIfChanged(a.updateHome,busy.get()?msg:tr("Доступна Nexora ","Nexora available · ")+v);a.updateHome.setEnabled(!busy.get());
 }
 static void prompt(Main a){
  String v=offered(a);if(v.isEmpty())return;
  new AlertDialog.Builder(a).setTitle("Nexora "+v).setMessage(tr("Скачать обновление с GitHub и открыть установщик Android?","Download from GitHub and open the Android installer?"))
   .setPositiveButton(tr("Обновить","Update"),(d,k)->{a.select(2,true);install(a,v);})
   .setNegativeButton(tr("Позже","Later"),(d,k)->{later=v;render(a);}).show();
 }
 static void resume(Main a){
  if(!busy.get()&&status.isEmpty()){
   if(Personal.prefs.getBoolean("release_in_progress",false)){
    status=tr("Предыдущая проверка была прервана. Нажми «Проверить обновления» для повтора.","Previous update check was interrupted. Check again manually.");
    Personal.prefs.edit().remove("release_in_progress").putString("release_issue",status).apply();
   }else status=Personal.prefs.getString("release_issue","");
  }
  render(a);UpdateJob.schedule(a,automatic());
  if(!pending.isEmpty()){
   String version=pending;pending="";
   if(a.getPackageManager().canRequestPackageInstalls())install(a,version);
   else status=tr("Установка не разрешена.","Installation not allowed.");
   return;
  }
  if(automatic()&&automaticDue())check(a,false,null);
 }
}
