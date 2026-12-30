package local.phonebridge;

import android.app.Notification;
import android.content.ComponentName;
import android.content.Context;
import android.media.MediaMetadata;
import android.media.session.MediaController;
import android.media.session.MediaSession;
import android.media.session.MediaSessionManager;
import android.media.session.PlaybackState;
import android.os.Handler;
import android.os.SystemClock;

import android.graphics.Bitmap;
import android.media.session.MediaController.PlaybackInfo;
import android.media.VolumeProvider;
import android.util.Base64;
import java.io.ByteArrayOutputStream;
import android.os.Looper;
import org.json.JSONObject;
import java.util.UUID;

// One current, opted-in Android media session. Metadata only; no audio access.
final class MediaBridge {
 static final Handler main=new Handler(Looper.getMainLooper());
 static MediaController current;
 static String session="", lastCommand="", lastState="", coverKey="", cover="";
 static volatile boolean coverDirty=true;
 static String coverId="",acknowledged="",labelPackage="",cachedLabel="";
 static long noMediaUntil;
 static boolean listening;
 // Only a live listener can invalidate a negative result before its short TTL.
 static synchronized JSONObject heartbeat(Context c)throws Exception{
  long now=SystemClock.elapsedRealtime();
  if(current==null&&listening&&Relay.connected&&now<noMediaUntil)return new JSONObject();
  JSONObject state=snapshot(c);
  noMediaUntil=current==null?now+5000:0;
  if(!state.optString("Cover").isEmpty()&&!coverId.isEmpty()){
   state.put("CoverID",coverId);
   if(coverId.equals(acknowledged))state.remove("Cover");
  }
  return state;
 }
 static Context app;
 static MediaSessionManager manager;
 static final Runnable refresh=()->{
  Context c=app;if(c==null)return;
  JSONObject event=snapshot(c);event.remove("Position");String state=event.toString();
  synchronized(MediaBridge.class){if(state.equals(lastState))return;lastState=state;}
  Hotspot h=Hotspot.instance;if(h!=null)h.signal();
 };
 static final MediaController.Callback callback=new MediaController.Callback(){
  @Override public void onMetadataChanged(MediaMetadata m){coverDirty=true;changed();}
  @Override public void onPlaybackStateChanged(PlaybackState s){changed();}
  @Override public void onSessionDestroyed(){changed();}
  @Override public void onAudioInfoChanged(PlaybackInfo info){changed();}
 };
 static final MediaSessionManager.OnActiveSessionsChangedListener listener=controllers->changed();
 static boolean isMedia(Notification n){
  if(n==null)return false;
  if(Notification.CATEGORY_TRANSPORT.equals(n.category))return true;
  if(n.extras==null)return false;
  String style=n.extras.getString(Notification.EXTRA_TEMPLATE,"");
  return n.extras.containsKey(Notification.EXTRA_MEDIA_SESSION)||style.endsWith("MediaStyle")||style.endsWith("DecoratedMediaCustomViewStyle");
 }
 static synchronized void changed(){noMediaUntil=0;main.removeCallbacks(refresh);main.postDelayed(refresh,220);}
 static synchronized void connect(Context c){
  app=c.getApplicationContext();
  if(manager!=null)try{manager.removeOnActiveSessionsChangedListener(listener);}catch(Exception ignored){}
  manager=c.getSystemService(MediaSessionManager.class);
  listening=false;
  try{manager.addOnActiveSessionsChangedListener(listener,new ComponentName(c,Relay.class),main);listening=true;}catch(Exception ignored){}
  changed();
 }
 static synchronized void disconnect(){
  if(manager!=null)try{manager.removeOnActiveSessionsChangedListener(listener);}catch(Exception ignored){}
  listening=false;manager=null;setCurrent(null);changed();
 }
 static boolean allowed(Context c,MediaController m){return c.getSharedPreferences("pb",0).getBoolean("allow:"+m.getPackageName(),false);}
 static void setCurrent(MediaController m){
  if(current!=null&&m!=null&&current.getSessionToken().equals(m.getSessionToken()))return;
  if(current!=null)try{current.unregisterCallback(callback);}catch(Exception ignored){}
  current=m;coverId=acknowledged="";coverDirty=true;coverKey="";cover="";session=m==null?"":UUID.randomUUID().toString();
  if(m!=null)try{m.registerCallback(callback,main);}catch(Exception ignored){}
 }
 static boolean playing(PlaybackState p){return p!=null&&(p.getState()==PlaybackState.STATE_PLAYING||p.getState()==PlaybackState.STATE_BUFFERING);}
 static boolean has(long a,long flag){return (a&flag)!=0;}
 static synchronized JSONObject snapshot(Context c){
  try{
   if(!Relay.connected||!Relay.accessGranted(c)){setCurrent(null);return new JSONObject();}
   MediaSessionManager mgr=c.getSystemService(MediaSessionManager.class);
   MediaController pick=null;
   for(MediaController m:mgr.getActiveSessions(new ComponentName(c,Relay.class))){
    if(!allowed(c,m))continue;
    PlaybackState candidate=m.getPlaybackState();if(candidate==null)continue;
    int state=candidate.getState();
    if(state==PlaybackState.STATE_NONE||state==PlaybackState.STATE_STOPPED||state==PlaybackState.STATE_ERROR||m.getMetadata()==null)continue;
    if(pick==null)pick=m;
    if(playing(candidate)){pick=m;break;}
   }
   setCurrent(pick);if(current==null)return new JSONObject();
   MediaMetadata md=current.getMetadata(); PlaybackState ps=current.getPlaybackState();if(md==null||ps==null)return new JSONObject();
   String title=Relay.trim(md.getText(MediaMetadata.METADATA_KEY_TITLE),240);
   if(title.isEmpty())title=Relay.trim(md.getText(MediaMetadata.METADATA_KEY_DISPLAY_TITLE),240);
   String artist=Relay.trim(md.getText(MediaMetadata.METADATA_KEY_ARTIST),240);
   String pkg=current.getPackageName();
   if(!pkg.equals(labelPackage)){
    labelPackage=pkg;cachedLabel=pkg;
    try{cachedLabel=c.getPackageManager().getApplicationLabel(c.getPackageManager().getApplicationInfo(pkg,0)).toString();}catch(Exception ignored){}
   }
   String label=cachedLabel;
   long a=ps.getActions();boolean running=playing(ps);
   PlaybackInfo info=current.getPlaybackInfo();
   boolean canVolume=info!=null&&info.getVolumeControl()==VolumeProvider.VOLUME_CONTROL_ABSOLUTE&&info.getMaxVolume()>0;
   int volume=canVolume?Math.max(0,Math.min(100,Math.round(100f*info.getCurrentVolume()/info.getMaxVolume()))):0;
   long duration=Math.max(0,md.getLong(MediaMetadata.METADATA_KEY_DURATION));
   long position=ps.getPosition(),stamp=ps.getLastPositionUpdateTime();
   float speed=ps.getState()==PlaybackState.STATE_PLAYING?ps.getPlaybackSpeed():0;
   if(!Float.isFinite(speed)||speed<0||speed>8)speed=0;
   if(position>=0&&stamp>0&&stamp<=SystemClock.elapsedRealtime())position+=(long)((SystemClock.elapsedRealtime()-stamp)*speed);
   position=Math.max(0,Math.min(duration,position));
   boolean seek=duration>0&&has(a,PlaybackState.ACTION_SEEK_TO);
   String track=UUID.nameUUIDFromBytes((session+"\n"+md.getString(MediaMetadata.METADATA_KEY_MEDIA_ID)+"\n"+title+"\n"+artist+"\n"+duration).getBytes(java.nio.charset.StandardCharsets.UTF_8)).toString();
   String previous=cover,artwork=artwork(md,title,artist);
   if(!previous.equals(artwork))coverId=artwork.isEmpty()?"":UUID.randomUUID().toString();
   return new JSONObject().put("Session",session).put("App",Relay.trim(label,120)).put("Title",title).put("Artist",artist).put("Playing",running).put("Cover",artwork).put("Volume",volume).put("CanVolume",canVolume).put("Duration",duration).put("Position",position).put("Speed",speed).put("CanSeek",seek).put("Track",track)
    .put("CanPrev",has(a,PlaybackState.ACTION_SKIP_TO_PREVIOUS)).put("CanNext",has(a,PlaybackState.ACTION_SKIP_TO_NEXT))
    .put("CanPlay",has(a,PlaybackState.ACTION_PLAY|PlaybackState.ACTION_PLAY_PAUSE)).put("CanPause",has(a,PlaybackState.ACTION_PAUSE|PlaybackState.ACTION_PLAY_PAUSE));
  }catch(Exception ignored){setCurrent(null);return new JSONObject();}
 }
 // Only local artwork supplied by the already-authorized media session.
 // Never look up or download a cover URI. Keep Bluetooth frames bounded.
 static String artwork(MediaMetadata md,String title,String artist){
  String key=session+"\n"+title+"\n"+artist+"\n"+md.getString(MediaMetadata.METADATA_KEY_MEDIA_ID);
  if(!coverDirty&&key.equals(coverKey))return cover;
  coverDirty=false;coverKey=key;cover="";
  try{
   Bitmap original=md.getBitmap(MediaMetadata.METADATA_KEY_ART);
   if(original==null)original=md.getBitmap(MediaMetadata.METADATA_KEY_ALBUM_ART);
   if(original==null)original=md.getBitmap(MediaMetadata.METADATA_KEY_DISPLAY_ICON);
   if(original==null||original.isRecycled())return cover;
   Bitmap bitmap=Bitmap.createScaledBitmap(original,128,128,true);
   try{for(int quality:new int[]{82,65,45,25}){
    ByteArrayOutputStream out=new ByteArrayOutputStream();if(!bitmap.compress(Bitmap.CompressFormat.JPEG,quality,out))break;
    byte[] data=out.toByteArray();if(data.length<=7200){cover=Base64.encodeToString(data,Base64.NO_WRAP);break;}
   }}finally{if(bitmap!=original)bitmap.recycle();}
  }catch(Exception ignored){}
  return cover;
 }
 static synchronized void receive(Context c,JSONObject r){
  if(r==null)return;
  acknowledged=r.optString("CoverAck");
  String id=r.optString("MediaCommandID"),target=r.optString("MediaSession"),action=r.optString("MediaAction");
  if(id.isEmpty()||id.equals(lastCommand))return;
  lastCommand=id;
  JSONObject state=snapshot(c);
  if(current==null||!target.equals(session)||!allowed(c,current))return;
  try{
   MediaController.TransportControls t=current.getTransportControls();
   if("prev".equals(action)&&state.optBoolean("CanPrev"))t.skipToPrevious();
   else if("next".equals(action)&&state.optBoolean("CanNext"))t.skipToNext();
   else if("play".equals(action)&&state.optBoolean("CanPlay")&&!state.optBoolean("Playing"))t.play();
   else if("pause".equals(action)&&state.optBoolean("CanPause")&&state.optBoolean("Playing"))t.pause();
   else if(action.startsWith("seek:")&&state.optBoolean("CanSeek")){
    String[] fields=action.split(":",3);
    if(fields.length!=3||!fields[1].equals(state.optString("Track")))return;
    long ms=Long.parseLong(fields[2]);if(ms<0||ms>state.optLong("Duration"))return;
    t.seekTo(ms);main.postDelayed(()->{Hotspot h=Hotspot.instance;if(h!=null)h.signal();},400);
   }
   else if(action.startsWith("volume:")&&state.optBoolean("CanVolume")){
    int percent=Integer.parseInt(action.substring(7));PlaybackInfo info=current.getPlaybackInfo();
    if(percent<0||percent>100||info==null||info.getVolumeControl()!=VolumeProvider.VOLUME_CONTROL_ABSOLUTE||info.getMaxVolume()<=0)return;
    current.setVolumeTo(Math.round(info.getMaxVolume()*percent/100f),0);
   } else return;
   changed();
  }catch(Exception ignored){}
 }
}
