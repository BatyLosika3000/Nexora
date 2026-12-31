package local.phonebridge;
import android.app.*;
import android.os.*;
import android.content.*;
import android.service.notification.*;
import android.util.Log;
import org.json.JSONObject;
import java.util.*;
import java.util.concurrent.*;

public class Relay extends NotificationListenerService {
 static class Target {
  String key,pkg,pair;
  Notification.Action action;
  RemoteInput input;
  long end=SystemClock.elapsedRealtime()+300000;
 }
 static final ConcurrentHashMap<String,Target> actions=new ConcurrentHashMap<>();
 static final ScheduledExecutorService worker=Link.scheduler();
 static final java.util.concurrent.atomic.AtomicBoolean polling=new java.util.concurrent.atomic.AtomicBoolean();
 static final ConcurrentHashMap<String,String> invalid=new ConcurrentHashMap<>();
 static volatile boolean connected;
 static volatile String replyStatus="";
 static PowerManager.WakeLock deliveryWake;
 static long generation,replyGrace;
 static final Handler deliveryTimer=new Handler(Looper.getMainLooper());
 static Runnable releaseDelivery;
 static Runnable releaseFor(long id){return ()->{
  synchronized(Relay.class){
   if(id==generation&&deliveryWake!=null&&deliveryWake.isHeld())try{deliveryWake.release();}catch(RuntimeException ignored){}
  }
 };}
 static synchronized long keepDeliveryAwake(Context c,boolean reply){
  if(releaseDelivery!=null)deliveryTimer.removeCallbacks(releaseDelivery);
  if(reply)replyGrace=SystemClock.elapsedRealtime()+(eventHints&&SystemClock.elapsedRealtime()<hintsUntil?2000:15000);
  try{
   if(deliveryWake==null){
    deliveryWake=c.getApplicationContext().getSystemService(PowerManager.class).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK,"PhoneBridge:Delivery");
    deliveryWake.setReferenceCounted(false);
   }
   deliveryWake.acquire(60000);
  }catch(Exception ignored){}
  return ++generation;
 }
 static synchronized void deliveryDone(long current){
  if(current!=generation)return;
  releaseDelivery=releaseFor(current);
  deliveryTimer.postDelayed(releaseDelivery,Math.max(0,replyGrace-SystemClock.elapsedRealtime()));
 }
 static volatile long hintsUntil;
 static volatile boolean pendingReply,eventHints;
 static void radioHint(Context context,String pending,boolean eventRadio,boolean eco){
  eventHints=eventRadio;
  // Retire expired actions during an existing radio event, without a new timer.
  long now=SystemClock.elapsedRealtime();
  for(Map.Entry<String,Target> e:actions.entrySet())if(e.getValue().end<=now)markInvalid(e.getKey(),e.getValue());
  pendingReply="1".equals(pending);
  if(pending.isEmpty()){hintsUntil=0;if(!actions.isEmpty()||!invalid.isEmpty())schedulePoll(context,RadioTiming.EVENT_IDLE_MS);return;}
  hintsUntil=SystemClock.elapsedRealtime()+(eco?RadioTiming.QUIET_LEASE_MS:eventRadio?RadioTiming.EVENT_LEASE_MS:6000);
  if(pendingReply||!invalid.isEmpty())startPoll(context);
  else if(!eventRadio&&!actions.isEmpty())schedulePoll(context,6100);
  else cancelFallback();
 }
 static final ListenerRecovery recovery=new ListenerRecovery();
 static Relay activeListener;
 static final Runnable retryBinding=()->ensureConnected(Personal.app);
 static volatile int listenerState;
 static void state(int value){
  if(listenerState==value)return;
  listenerState=value;
  Hotspot h=Hotspot.instance;if(h!=null&&h.live)h.signal();
 }
 static boolean accessGranted(Context c){
  try{return c.getSystemService(NotificationManager.class).isNotificationListenerAccessGranted(new ComponentName(c,Relay.class));}
  catch(Exception e){return false;}
 }
 static void beginRecovery(Context c){
  if(!connected){recovery.reset();deliveryTimer.removeCallbacks(retryBinding);}
  ensureConnected(c);
 }
 static void ensureConnected(Context c){
  if(Looper.myLooper()!=Looper.getMainLooper()){deliveryTimer.post(retryBinding);return;}
  boolean granted=accessGranted(c);
  long now=SystemClock.elapsedRealtime();
  state(!granted?ListenerRecovery.DENIED:connected?ListenerRecovery.CONNECTED:ListenerRecovery.WAITING);
  if(!granted||connected){
   deliveryTimer.removeCallbacks(retryBinding);recovery.reset();return;
  }
  if(!recovery.request(now,true,false)){
   if(!deliveryTimer.hasCallbacks(retryBinding))deliveryTimer.postDelayed(retryBinding,recovery.due-now);
   return;
  }
  ComponentName name=new ComponentName(c,Relay.class);
  if(recovery.refreshComponent()){
   // Ask PackageManager to re-evaluate an already enabled service once.
   // Both values leave the manifest-enabled component active. Never
   // override an explicit disable or change notification access.
   try{
    android.content.pm.PackageManager pm=c.getPackageManager();
    int setting=pm.getComponentEnabledSetting(name);
    if(setting==android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_DEFAULT||
       setting==android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_ENABLED){
     int next=setting==0?android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_ENABLED:android.content.pm.PackageManager.COMPONENT_ENABLED_STATE_DEFAULT;
     pm.setComponentEnabledSetting(name,next,android.content.pm.PackageManager.DONT_KILL_APP);
    }
   }catch(RuntimeException e){Log.w("PhoneBridgeRelay","Component refresh unavailable");}
  }
  try{requestRebind(name);}catch(RuntimeException e){Log.w("PhoneBridgeRelay","Rebind unavailable");}
  deliveryTimer.removeCallbacks(retryBinding);
  deliveryTimer.postDelayed(retryBinding,Math.max(1,recovery.due-SystemClock.elapsedRealtime()));
 }
 static void markInvalid(String id,Target target){
  if(actions.remove(id,target)&&invalid.size()<256)invalid.put(id,target.pair);
 }
 static void clearActions(){for(Map.Entry<String,Target> e:actions.entrySet())markInvalid(e.getKey(),e.getValue());}
 static void invalidate(String key){for(Map.Entry<String,Target> e:actions.entrySet())if(e.getValue().key.equals(key))markInvalid(e.getKey(),e.getValue());}
 @Override public void onListenerConnected(){super.onListenerConnected();activeListener=this;connected=true;deliveryTimer.removeCallbacks(retryBinding);recovery.reset();state(ListenerRecovery.CONNECTED);MediaBridge.connect(this);try{DismissSync.reconcile(getActiveNotifications());}catch(RuntimeException ignored){}Log.i("PhoneBridgeRelay","Listener connected");}
 @Override public void onNotificationRemoved(StatusBarNotification sb){if(MediaBridge.isMedia(sb.getNotification())){MediaBridge.changed();return;}DismissSync.removed(sb.getKey());invalidate(sb.getKey());if(!invalid.isEmpty())startPoll(getApplicationContext());}
 private void lost(){
  if(activeListener!=null&&activeListener!=this)return;
  if(activeListener==this){
   activeListener=null;connected=false;state(ListenerRecovery.WAITING);MediaBridge.disconnect();clearActions();startPoll(getApplicationContext());
  }
  deliveryTimer.removeCallbacks(retryBinding);
  deliveryTimer.postDelayed(retryBinding,600);
 }
 @Override public void onListenerDisconnected(){super.onListenerDisconnected();lost();}
 @Override public void onDestroy(){lost();super.onDestroy();}
 static void replyState(String message){replyStatus=message;Log.i("PhoneBridgeReply",message);}
 Target find(StatusBarNotification sb){
  SharedPreferences prefs=getSharedPreferences("pb",0);
  Notification n=sb.getNotification();
  if(!prefs.getBoolean("replies",false)||n.actions==null||actions.size()>=64)return null;
  Target fallback=null;
  for(Notification.Action a:n.actions){
   if(a==null||a.actionIntent==null||a.getRemoteInputs()==null||!sb.getPackageName().equals(a.actionIntent.getCreatorPackage()))continue;
   if(Build.VERSION.SDK_INT>=31&&a.actionIntent.isImmutable())continue;
   int kind=a.getSemanticAction();
   if(kind!=Notification.Action.SEMANTIC_ACTION_REPLY&&kind!=Notification.Action.SEMANTIC_ACTION_NONE)continue;
   for(RemoteInput ri:a.getRemoteInputs()){
    if(!ri.getAllowFreeFormInput())continue;
    Target t=new Target();t.action=a;t.input=ri;t.key=sb.getKey();t.pkg=sb.getPackageName();t.pair=PairStore.get();
    if(kind==Notification.Action.SEMANTIC_ACTION_REPLY)return t;
    String label=String.valueOf(a.title).toLowerCase(Locale.ROOT);
    if(label.contains("ответить")||label.equals("reply")||label.equals("respond"))fallback=t;
   }
  }
  return fallback;
 }
 static ScheduledFuture<?> fallback;
 static int pollFailures;
 static synchronized void schedulePoll(Context context,int delay){
  if(fallback!=null)fallback.cancel(false);
  fallback=worker.schedule(()->startPoll(context),delay,TimeUnit.MILLISECONDS);
 }
 static synchronized void cancelFallback(){if(fallback!=null){fallback.cancel(false);fallback=null;}}
 static void startPoll(Context context){
  if(polling.compareAndSet(false,true))worker.execute(()->poll(context));
 }
 static void poll(Context context){
  int delay=1500;
  try{
   SharedPreferences p=context.getSharedPreferences("pb",0);
   String pair=PairStore.get();
   if(pair.isEmpty()){clearActions();invalid.clear();return;}
   if(!p.getBoolean("replies",false))clearActions();
   org.json.JSONArray ids=new org.json.JSONArray(), stale=new org.json.JSONArray();
   ArrayList<String> revoked=new ArrayList<>();
   for(Map.Entry<String,Target> e:actions.entrySet()){
    Target t=e.getValue();
    if(t.end<=SystemClock.elapsedRealtime()||!pair.equals(t.pair)||!p.getBoolean("allow:"+t.pkg,false))markInvalid(e.getKey(),t);
    else ids.put(e.getKey());
   }
   for(Map.Entry<String,String> e:invalid.entrySet()){
    if(!pair.equals(e.getValue()))invalid.remove(e.getKey(),e.getValue());
    else {stale.put(e.getKey());revoked.add(e.getKey());}
   }
   if(ids.length()==0&&revoked.isEmpty())return;
   if(revoked.isEmpty()&&!pendingReply&&SystemClock.elapsedRealtime()<hintsUntil)return;
   String[] parts=pair.split("[|]");
   JSONObject response=Link.exchange(parts,new JSONObject().put("IDs",ids).put("InvalidIDs",stale));
   for(String id:revoked)invalid.remove(id,pair);
   pollFailures=0;
   pendingReply=false;
   if(response==null)return;
   String id=response.getString("ID"),text=response.getString("Text");
   replyState("Команда ответа получена");
   FutureTask<String> task=new FutureTask<>(()->{
    Target t=actions.remove(id);
    if(t==null||t.end<=SystemClock.elapsedRealtime())return "stale";
    if(!pair.equals(t.pair)||!pair.equals(PairStore.get())||!p.getBoolean("replies",false)||!p.getBoolean("allow:"+t.pkg,false))return "disabled";
    if(text.trim().isEmpty()||text.length()>2000)return "invalid_text";
    KeyguardManager keyguard=context.getSystemService(KeyguardManager.class);
    if(keyguard.isDeviceLocked()||keyguard.isKeyguardLocked()){
     if(!p.getBoolean("replies_locked",false))return "locked";
     if(Build.VERSION.SDK_INT<31||t.action.isAuthenticationRequired())return "auth_required";
    }
    try{
     Intent intent=new Intent();
     Bundle results=new Bundle();results.putCharSequence(t.input.getResultKey(),text);
     RemoteInput.addResultsToIntent(new RemoteInput[]{t.input},intent,results);
     RemoteInput.setResultsSource(intent,RemoteInput.SOURCE_FREE_FORM_INPUT);
     t.action.actionIntent.send(context,0,intent);
     return "ok";
    }catch(PendingIntent.CanceledException e){return "cancelled";}
    catch(SecurityException e){return "security";}
    catch(Exception e){Log.w("PhoneBridgeReply","Send failed: "+e.getClass().getSimpleName());return "failed";}
   });
   new Handler(Looper.getMainLooper()).post(task);
   String result="timeout";
   try{result=task.get(5,TimeUnit.SECONDS);}catch(Exception e){task.cancel(false);}
   replyState("Результат Android: "+result);
   Link.exchange(parts,new JSONObject().put("Ack",id).put("Result",result));
  }catch(Exception e){delay=RadioTiming.backoff(pollFailures++);Log.w("PhoneBridgeReply","Poll failed: "+e.getClass().getSimpleName());}
  finally{
   polling.set(false);
   if(!invalid.isEmpty()||pendingReply||!actions.isEmpty()&&(!eventHints||SystemClock.elapsedRealtime()>=hintsUntil))schedulePoll(context,pollFailures>0?delay:SystemClock.elapsedRealtime()<hintsUntil?6500:delay);
   else cancelFallback();
  }
 }
 static final ThreadPoolExecutor queue=new ThreadPoolExecutor(1,1,30,TimeUnit.SECONDS,new ArrayBlockingQueue<Runnable>(32),new ThreadPoolExecutor.DiscardOldestPolicy());
 static String trim(Object value,int max){String s=value==null?"":value.toString().trim();return s.substring(0,Math.min(max,s.length()));}
 public void onNotificationPosted(StatusBarNotification sb){
 if(MediaBridge.isMedia(sb.getNotification())){MediaBridge.changed();return;}
 long elapsed=SystemClock.elapsedRealtime();
 for(Map.Entry<String,Target> e:actions.entrySet())if(e.getValue().end<=elapsed)markInvalid(e.getKey(),e.getValue());
 invalidate(sb.getKey());
 if(!invalid.isEmpty())startPoll(getApplicationContext());
 String pkg=sb.getPackageName();
 if(!getSharedPreferences("pb",0).getBoolean("allow:"+pkg,false))return;
 Notification n=sb.getNotification();
 boolean incoming=incomingCall(n);
 if((sb.isOngoing()&&!incoming)||(n.flags&Notification.FLAG_GROUP_SUMMARY)!=0||n.visibility==Notification.VISIBILITY_SECRET)return;
 String title=trim(n.extras.getCharSequence(Notification.EXTRA_TITLE),240);
 String body=trim(n.extras.getCharSequence(Notification.EXTRA_BIG_TEXT),1200);
 if(body.isEmpty())body=trim(n.extras.getCharSequence(Notification.EXTRA_TEXT),1200);
 if(body.isEmpty()){
  CharSequence[] lines=n.extras.getCharSequenceArray(Notification.EXTRA_TEXT_LINES);
  if(lines!=null){StringBuilder expanded=new StringBuilder();for(CharSequence line:lines){if(line!=null&&expanded.length()<1200){if(expanded.length()>0)expanded.append("\n");expanded.append(trim(line,1200));}}body=trim(expanded,1200);}
 }
 if(title.isEmpty()&&body.isEmpty())return;
 String app=pkg;
 try{app=getPackageManager().getApplicationLabel(getPackageManager().getApplicationInfo(pkg,0)).toString();}catch(Exception ignored){}
 String source=DismissSync.source(sb.getKey());
 send(this,pkg,app,title,body,find(sb),source,incoming?"call":"");
 }
 static boolean incomingCall(Notification n){
  if(!Notification.CATEGORY_CALL.equals(n.category)||n.extras==null)return false;
  if(Build.VERSION.SDK_INT>=31&&n.extras.getInt(Notification.EXTRA_CALL_TYPE,0)==Notification.CallStyle.CALL_TYPE_INCOMING)return true;
  if(n.actions==null)return false;
  boolean answer=false,decline=false;
  for(Notification.Action a:n.actions){
   if(a==null||a.actionIntent==null)continue;
   String label=String.valueOf(a.title).trim().toLowerCase(Locale.ROOT);
   answer|=label.equals("answer")||label.equals("accept")||label.equals("ответить")||label.equals("принять");
   decline|=label.equals("decline")||label.equals("reject")||label.equals("отклонить")||label.equals("сбросить");
  }
  return answer&&decline;
 }
 static final LinkedHashMap<String,Boolean> iconCache=new LinkedHashMap<>();
 // Only the single notification worker touches this bounded cache.
 static final android.util.LruCache<String,String> encodedIcons=new android.util.LruCache<>(32);
 static String appIcon(Context context,String pkg){
  if(pkg.isEmpty())return "";
  try{
   Hotspot h=Hotspot.instance;
   int size=h!=null&&h.eco&&!PairStore.lan()?24:48;
   String cacheKey=size+":"+pkg;
   String cached=encodedIcons.get(cacheKey);
   if(cached!=null)return cached;
   android.graphics.drawable.Drawable drawable=context.getPackageManager().getApplicationIcon(pkg);
   android.graphics.Bitmap bitmap=android.graphics.Bitmap.createBitmap(size,size,android.graphics.Bitmap.Config.ARGB_8888);
   drawable.setBounds(0,0,size,size);drawable.draw(new android.graphics.Canvas(bitmap));
   java.io.ByteArrayOutputStream data=new java.io.ByteArrayOutputStream();
   bitmap.compress(android.graphics.Bitmap.CompressFormat.PNG,100,data);bitmap.recycle();
   byte[] image=data.toByteArray();
   if(image.length>12000)return "";
   String icon=android.util.Base64.encodeToString(image,android.util.Base64.NO_WRAP);
   encodedIcons.put(cacheKey,icon);
   return icon;
  }catch(Exception e){return "";}
 }
 static void send(Context context,String pkg,String app,String title,String body){
 send(context,pkg,app,title,body,null,"","");
 }
 static void send(Context context,String pkg,String app,String title,String body,Target target,String source,String kind){
 SharedPreferences prefs=context.getSharedPreferences("pb",0);
 String pair=PairStore.get();
 if(pair.isEmpty()){prefs.edit().putString("status","Сначала отсканируй QR").apply();return;}
 long now=System.currentTimeMillis();
 String id=UUID.randomUUID().toString();
 DismissSync.posted(pair,id,source);
 if(target!=null)actions.put(id,target);
 Context application=context.getApplicationContext();
 long delivery=keepDeliveryAwake(application,target!=null);
 if(target!=null&&(!eventHints||pendingReply||SystemClock.elapsedRealtime()>=hintsUntil))startPoll(application);
 queue.execute(()->{
 try{
 String[] parts=pair.split("[|]");
 String icon=appIcon(application,pkg);
 // Reuse a known app icon only for this process and paired PC.
 String iconKey=icon.isEmpty()?"":UUID.nameUUIDFromBytes(icon.getBytes(java.nio.charset.StandardCharsets.US_ASCII)).toString();
 for(int i=0;i<3;i++){
 if(!pair.equals(PairStore.get())||(!source.isEmpty()&&!DismissSync.live(pair,id))||(!pkg.isEmpty()&&!prefs.getBoolean("allow:"+pkg,false))||System.currentTimeMillis()-now>60000)return;
 try{
 JSONObject obj=new JSONObject().put("ID",id).put("Time",now).put("App",trim(app,96)).put("Title",title).put("Body",body).put("Source",source).put("Kind",kind).put("Icon",icon).put("Reply",actions.containsKey(id));
 Hotspot h=Hotspot.instance;
 if(h!=null&&h.eco&&!iconKey.isEmpty()){
  obj.put("IconKey",iconKey);
  if(iconCache.containsKey(pair+iconKey))obj.remove("Icon");
 }
 JSONObject ack=Link.exchange(parts,obj);
 if(ack!=null&&id.equals(ack.optString("ID"))&&!"1".equals(ack.optString("IconSaved")))iconCache.remove(pair+iconKey);
 if(ack!=null&&id.equals(ack.optString("ID"))&&"1".equals(ack.optString("IconSaved"))){
   iconCache.put(pair+iconKey,true);
   if(iconCache.size()>64)iconCache.remove(iconCache.keySet().iterator().next());
 }
 if(pair.equals(PairStore.get()))prefs.edit().putString("status", (PairStore.lan()?"Доставлено по локальной сети · ":"Доставлено по Bluetooth · ")+android.text.format.DateFormat.format("HH:mm:ss",now)).apply();
 return;
 }catch(Exception e){
 if(pair.equals(PairStore.get()))prefs.edit().putString("status", (PairStore.lan()?"Нет связи по локальной сети · ":"Нет связи по Bluetooth · ")+e.getClass().getSimpleName()).apply();
 if(i<2)android.os.SystemClock.sleep(1200L*(i+1));
 }
 }
 }finally{deliveryDone(delivery);}
 });
 }
}