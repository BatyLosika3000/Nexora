package local.phonebridge;

import android.app.*;

import android.content.*;

import android.os.*;
import org.json.JSONObject;
import java.util.UUID;
import java.util.concurrent.*;

public final class Hotspot extends Service {
 static volatile Hotspot instance;
 final Direct direct=new Direct(this);
 final Proximity proximity=new Proximity(this);
 final String session=UUID.randomUUID().toString();
 final ScheduledExecutorService worker=Link.scheduler();
 final java.util.concurrent.atomic.AtomicBoolean immediate=new java.util.concurrent.atomic.AtomicBoolean();
 final Handler main=new Handler(Looper.getMainLooper());
 volatile String pair;
 volatile boolean live;
 volatile int battery=-1;
 volatile boolean charging;
 boolean linkWakeRegistered;
 android.net.ConnectivityManager.NetworkCallback wlanChanges;
 final Runnable refreshNetwork=()->{
  if(!live)return;
  LanLink.networkChanged();
  wifiUntil=0;localAt=0;
  signal(true);
 };
 void wlanChanged(){
  // Android typically delivers availability and address changes together.
  main.removeCallbacks(refreshNetwork);main.postDelayed(refreshNetwork,180);
 }
 volatile long wifiUntil;
 String wifiIPs="";boolean wifiKnown;
 void wifiAddresses(JSONObject target)throws Exception{
  long now=SystemClock.elapsedRealtime();
  if(now>=wifiUntil){
   wifiUntil=now+(transfer||preparing?2000:5000);
   WifiPresence.write(this,target);
   wifiIPs=target.optString("WiFiIPv4");wifiKnown=target.optBoolean("WiFiIPv4Known");
  }else target.put("WiFiIPv4",wifiIPs).put("WiFiIPv4Known",wifiKnown);
 }
 void watchWlan(){
  try{
   android.net.ConnectivityManager cm=getSystemService(android.net.ConnectivityManager.class);
   wlanChanges=new android.net.ConnectivityManager.NetworkCallback(){
    public void onAvailable(android.net.Network n){wlanChanged();}
    public void onLost(android.net.Network n){wlanChanged();}
    public void onLinkPropertiesChanged(android.net.Network n,android.net.LinkProperties lp){wlanChanged();}
   };
   cm.registerNetworkCallback(new android.net.NetworkRequest.Builder()
     .addTransportType(android.net.NetworkCapabilities.TRANSPORT_WIFI)
     .addCapability(android.net.NetworkCapabilities.NET_CAPABILITY_NOT_VPN).build(),wlanChanges);
  }catch(RuntimeException ignored){wlanChanges=null;}
 }
 void unwatchWlan(){main.removeCallbacks(refreshNetwork);if(wlanChanges!=null)try{getSystemService(android.net.ConnectivityManager.class).unregisterNetworkCallback(wlanChanges);}catch(RuntimeException ignored){}wlanChanges=null;}

 final BroadcastReceiver linkWakeReceiver=new BroadcastReceiver(){
  @Override public void onReceive(Context c,Intent i){
   String action=i.getAction();
   if(!live)return;
   if(Intent.ACTION_BATTERY_CHANGED.equals(action)){
    int level=i.getIntExtra(BatteryManager.EXTRA_LEVEL,-1),scale=i.getIntExtra(BatteryManager.EXTRA_SCALE,0);
    int percent=level>=0&&scale>0?Math.min(100,level*100/scale):-1;
    boolean plugged=i.getIntExtra(BatteryManager.EXTRA_PLUGGED,0)!=0;
    if(battery!=percent||charging!=plugged){battery=percent;charging=plugged;signal();}
    return;
   }
   if(Intent.ACTION_SCREEN_OFF.equals(action)){signal();return;}
   if(Intent.ACTION_SCREEN_ON.equals(action)||Intent.ACTION_USER_PRESENT.equals(action)){if(!Relay.connected&&Intent.ACTION_USER_PRESENT.equals(action))Relay.beginRecovery(Hotspot.this);DropInbox.schedulePending(Hotspot.this);ClipboardBridge.resumeOnce(Hotspot.this);signal(true);}

  }
 };
 boolean btWakeRegistered;
 final BroadcastReceiver btWakeReceiver=new BroadcastReceiver(){
  public void onReceive(Context c,Intent i){
   if(!live||PairStore.lan()||!android.bluetooth.BluetoothAdapter.ACTION_STATE_CHANGED.equals(i.getAction()))return;
   try{
    int state=i.getIntExtra(android.bluetooth.BluetoothAdapter.EXTRA_STATE,-1);
    android.bluetooth.BluetoothAdapter adapter=android.bluetooth.BluetoothAdapter.getDefaultAdapter();
    if(adapter==null||adapter.getState()!=state)return;
    if(state==android.bluetooth.BluetoothAdapter.STATE_OFF){proximity.stop();try{worker.execute(Link::end);}catch(RejectedExecutionException ignored){}}
    if(state==android.bluetooth.BluetoothAdapter.STATE_ON){proximity.resetRecovery();signal(true);}
   }catch(RuntimeException ignored){}
  }
 };
 final Runnable timeout=new Runnable(){public void run(){
  if(!live)return;
  if(!Relay.connected)Relay.ensureConnected(Hotspot.this);
  direct.check();


  main.postDelayed(this,Relay.connected||!Relay.accessGranted(Hotspot.this)?60000:15000);
 }};
 public IBinder onBind(Intent i){return null;}
 void refreshNotification(){
  NotificationManager nm=getSystemService(NotificationManager.class);
  nm.createNotificationChannel(new NotificationChannel("hot",Lang.t("Автоматическая связь"),NotificationManager.IMPORTANCE_LOW));
  PendingIntent stop=PendingIntent.getService(this,1,new Intent(this,Hotspot.class).setAction("stop"),PendingIntent.FLAG_IMMUTABLE);
  PendingIntent open=PendingIntent.getActivity(this,2,new Intent(this,Main.class),PendingIntent.FLAG_IMMUTABLE);
  int small=getResources().getIdentifier("ic_status_nexora","drawable",getPackageName());
  startForeground(23,new Notification.Builder(this,"hot").setSmallIcon(small!=0?small:android.R.drawable.stat_sys_data_bluetooth)
   .setContentTitle(PairStore.lan()?Lang.t("Nexora · локальная сеть"):"Nexora · Bluetooth").setContentText(Lang.t("Уведомления и передача файлов")).setContentIntent(open)
   .addAction(new Notification.Action.Builder(null,Lang.t("Остановить"),stop).build()).setOngoing(true).build());
 }
 public void onCreate(){
  super.onCreate();
  refreshNotification();
  instance=this;live=true;pair=PairStore.get();
  IntentFilter wakeFilter=new IntentFilter(Intent.ACTION_SCREEN_ON);
  wakeFilter.addAction(Intent.ACTION_USER_PRESENT);
  wakeFilter.addAction(Intent.ACTION_SCREEN_OFF);
  wakeFilter.addAction(Intent.ACTION_BATTERY_CHANGED);
  if(Build.VERSION.SDK_INT>=33)registerReceiver(linkWakeReceiver,wakeFilter,Context.RECEIVER_NOT_EXPORTED);
  else registerReceiver(linkWakeReceiver,wakeFilter);
  linkWakeRegistered=true;
  if(!PairStore.lan()){
  IntentFilter btFilter=new IntentFilter(android.bluetooth.BluetoothAdapter.ACTION_STATE_CHANGED);
  try{
   if(Build.VERSION.SDK_INT>=33)registerReceiver(btWakeReceiver,btFilter,Context.RECEIVER_EXPORTED);
   else registerReceiver(btWakeReceiver,btFilter);
   btWakeRegistered=true;
  }catch(RuntimeException ignored){}
  }
  watchWlan();
  DropInbox.schedulePending(this);
  main.post(timeout);
  signal();
 }
 public int onStartCommand(Intent i,int flags,int id){ if(i!=null&&"stop".equals(i.getAction())){Resume.disable(this);return START_NOT_STICKY;}
 if(!getSharedPreferences("pb",0).getBoolean("automatic",false)){stopSelf();return START_NOT_STICKY;}
 return START_STICKY;}
 // The worker owns the timer. An event supersedes the pending periodic ping.
 ScheduledFuture<?> timer;
 // The authenticated GATT callback may arrive while the screen is off.
 // Hold the CPU only for handling this event, never for the idle interval.
 boolean urgentPending;
 PowerManager.WakeLock eventWake;
 void signal(){signal(false);}
 synchronized void signal(boolean urgent){
  if(!live)return;
  if(urgent){
   urgentPending=true;
   try{
    if(eventWake==null){
     eventWake=getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"PhoneBridge:GattEvent");
     eventWake.setReferenceCounted(false);
    }
    eventWake.acquire(20000);
   }catch(Exception ignored){}
  }
  if(!immediate.compareAndSet(false,true))return;
  try{worker.execute(()->{
   synchronized(Hotspot.this){
    immediate.set(false);
    if(urgentPending)nextAttempt=0;
    urgentPending=false;
   }
   try{
    if(timer!=null)timer.cancel(false);
    cycle();
   }finally{
    synchronized(Hotspot.this){if(!urgentPending)releaseEventWake();}
   }
  });}catch(RejectedExecutionException ignored){immediate.set(false);urgentPending=false;releaseEventWake();}
 }
 synchronized void releaseEventWake(){
  if(eventWake!=null&&eventWake.isHeld())try{eventWake.release();}catch(Exception ignored){}
 }
 long recentUntil,nextAttempt;
 int failures;
 volatile boolean preparing,transfer,bleReady,eventRadio,lanEvents,eco;
 void cycle(){
  if(!live)return;
  long now=SystemClock.elapsedRealtime();
  if(now>=nextAttempt)ping();
  now=SystemClock.elapsedRealtime();
  boolean interactive=getSystemService(PowerManager.class).isInteractive();
  int ms=RadioTiming.delay(interactive,!Relay.actions.isEmpty(),preparing,transfer,now<recentUntil,bleReady&&proximity.wake.linked(),eventRadio);
  if(PairStore.lan())ms=RadioTiming.lanDelay(interactive,preparing,transfer,now<recentUntil,lanEvents&&LanLink.eventsReady());
  boolean confirmed=PairStore.lan()?lanEvents&&LanLink.eventsReady():eventRadio&&proximity.wake.linked();
  ms=RadioTiming.idle(ms,eco&&confirmed,preparing||transfer||now<recentUntil||Upload.busy.get(),interactive);
  if(live)try{timer=worker.schedule(this::cycle,nextAttempt>now?nextAttempt-now:ms,TimeUnit.MILLISECONDS);}
  catch(RejectedExecutionException ignored){}
 }
 void ping(){
  try{
   if(!live)return;
   if(pair.isEmpty()||!pair.equals(PairStore.get())){stopSelf();return;}
   JSONObject b=new JSONObject().put("Session",session).put("EventRadio",true).put("PersistentRadio",true);
   b.put("Eco",true).put("Listener",Relay.listenerState).put("ScreenOn",getSystemService(PowerManager.class).isInteractive()).put("Battery",battery).put("Charging",charging)
    .put("Locked",getSystemService(KeyguardManager.class).isDeviceLocked());
   wifiAddresses(b);
   if(PairStore.lan())LanLink.advertise(b);
   localAddresses(b);
   if(!PairStore.lan()){direct.beacon(b);proximity.beacon(b);}
   DropInbox.beacon(b);
   Upload.beacon(b);
   b.put("ClipboardVersion",1).put("UploadVersion",1);
   JSONObject packet=new JSONObject().put("Radio",b).put("Media",MediaBridge.heartbeat(this));
   DismissSync.Batch batch=DismissSync.attach(pair,packet);
   JSONObject r=Link.exchange(pair.split("[|]"),packet);
   if(r==null||!"radio".equals(r.optString("ID")))throw new java.io.IOException("radio");
   DismissSync.ack(batch,r);
   bleReady="1".equals(r.optString("WakeReady"));
   eventRadio=bleReady&&proximity.wake.linked()&&"1".equals(r.optString("EventRadio"));
   preparing="1".equals(r.optString("Preparing"));
   transfer=r.has("Drop");
   if(transfer||r.has("DirectHold"))recentUntil=SystemClock.elapsedRealtime()+10000;
   lanEvents=PairStore.lan()&&"1".equals(r.optString("LanEvents"))&&LanLink.eventsReady();
   eco="1".equals(r.optString("Eco"))&&(eventRadio||lanEvents);
   Relay.radioHint(getApplicationContext(),r.optString("ReplyPending",""),eventRadio||lanEvents,eco);
   if(!PairStore.lan())proximity.update(r.optString("ProximityTag",""),"1".equals(r.optString("ProximityLowPower")),eventRadio,eco,"1".equals(r.optString("PauseBeacon")));
   MediaBridge.receive(this,r);
   Upload.update(r);
   if(!PairStore.lan())direct.update(r);
   DropInbox.receive(this,pair,r,session);
   failures=0;nextAttempt=0;
  }catch(Exception ignored){bleReady=false;eventRadio=false;lanEvents=false;eco=false;Relay.radioHint(getApplicationContext(),"",false,false);nextAttempt=SystemClock.elapsedRealtime()+RadioTiming.retry(failures++,PairStore.lan());}
 }
 volatile long localAt;String localIPs="";boolean localKnown;
 void localAddresses(JSONObject b)throws Exception{
  long now=SystemClock.elapsedRealtime();
  if(localAt==0||now-localAt>=(transfer||preparing?2000:5000)){
   localAt=now;localKnown=false;
   try {
    java.util.LinkedHashSet<String> ips=new java.util.LinkedHashSet<>();
    for(java.net.NetworkInterface n:java.util.Collections.list(java.net.NetworkInterface.getNetworkInterfaces())){
     if(!n.isUp()||n.isLoopback())continue;
     for(java.net.InetAddress a:java.util.Collections.list(n.getInetAddresses()))
      if(a instanceof java.net.Inet4Address&&a.isSiteLocalAddress())ips.add(a.getHostAddress());
    }
    localIPs=android.text.TextUtils.join(",",ips);localKnown=!ips.isEmpty();
   }catch(Exception ignored){}
  }
  b.put("LocalIPv4Known",localKnown).put("LocalIPv4",localIPs);
 }
 public void onDestroy(){live=false;LanLink.end();unwatchWlan();if(btWakeRegistered){unregisterReceiver(btWakeReceiver);btWakeRegistered=false;}Upload.cancel();ClipboardBridge.clear();if(linkWakeRegistered){unregisterReceiver(linkWakeReceiver);linkWakeRegistered=false;}CameraDrop.stop();DockOverlay.close();proximity.close();direct.close();instance=null;main.removeCallbacks(timeout);worker.shutdownNow();releaseEventWake();super.onDestroy();}
}
