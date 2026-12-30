package local.phonebridge;

import android.content.*;
import android.graphics.*;
import android.os.*;
import android.view.*;
import android.view.animation.*;
import org.json.*;


// A short-lived view for the file progress and inbox.
// Only the visible card area owns an overlay window.
final class DockOverlay extends View {
 static DockOverlay current;
 static boolean editing;
 static final Handler ui=new Handler(Looper.getMainLooper());


 final DockStyle style=DockStyle.load();
 final DockArt art=new DockArt();
 final WindowManager wm;
 final int mode;
 final float scale;
 final String token;
 String title="",subtitle="";
 float fraction;
 boolean registered;
 final BroadcastReceiver off=new BroadcastReceiver(){public void onReceive(Context c,Intent i){close();}};
 final Runnable closeLater=()->{if(current==this)close();};
 static void clearMode(int m){if(current!=null&&current.mode==m)close();}
 static void close(){
  DockOverlay v=current;if(v==null)return;current=null;
  ui.removeCallbacks(v.closeLater);
  if(v.registered)try{v.getContext().unregisterReceiver(v.off);}catch(Exception ignored){}
  try{v.wm.removeViewImmediate(v);}catch(Exception ignored){}
 }
 static boolean ready(Context c){return !editing&&CameraDrop.awake(c)&&CameraDrop.allowed(c);}
 static void transfer(Context c,String key,float value){
  if(current!=null&&current.mode==3&&current.token.equals(key)){current.fraction=value;current.invalidate();return;}
  close();DockStyle style=DockStyle.load();
  if(!ready(c)||!style.on("progress",style.shape()==6))return;
  show(c,3,key);
  if(current!=null){current.title=DockStyle.tr("Передача файла","File transfer");current.fraction=value;}
 }
 static void inbox(Context c){
  if(!ready(c))return;
  JSONArray items=DropInbox.entries(c);if(items.length()==0)return;
  show(c,2,"");
  if(current!=null){
   JSONObject a=items.optJSONObject(0),b=items.optJSONObject(1);
   current.title=current.style.on("private",false)?"Nexora":a==null?"":a.optString("Name");current.subtitle=current.style.on("private",false)||b==null?DockStyle.tr("Открыть список","Open inbox"):b.optString("Name");
   ui.postDelayed(current.closeLater,6000);
  }
 }
 static void show(Context c,int mode,String id){
  close();if(!ready(c))return;
  try{
   DockOverlay v=new DockOverlay(c.getApplicationContext(),mode,id);current=v;v.attach();
  }catch(RuntimeException ex){close();}
 }
 DockOverlay(Context c,int m,String id){
  super(c);mode=m;token=id;wm=c.getSystemService(WindowManager.class);
  scale=Math.min(getResources().getDisplayMetrics().density*style.scale(m)/100f,(float)getResources().getDisplayMetrics().widthPixels/DockArt.width(m));
  setLayerType(LAYER_TYPE_SOFTWARE,null);
  if(m==2)setOnClickListener(v->{
   close();
   try{c.startActivity(new Intent(c,InboxActivity.class).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));}catch(Exception ignored){}
  });
 }
 void attach(){
  int flags=WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE|WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL;
  if(mode==3)flags|=WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE;
  WindowManager.LayoutParams lp=new WindowManager.LayoutParams(Math.round(DockArt.width(mode)*scale),Math.round(DockArt.height(mode)*scale),WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,flags,PixelFormat.TRANSLUCENT);
  lp.gravity=Gravity.TOP|Gravity.CENTER_HORIZONTAL;
  lp.y=Math.round(getResources().getDisplayMetrics().density*(style.n("offset",10)+Math.max(0,style.n("y",0)+style.n("radius",0))));
  if(mode==3)lp.alpha=.79f;lp.setTitle("Nexora");wm.addView(this,lp);
  if(Build.VERSION.SDK_INT>=33)getContext().registerReceiver(off,new IntentFilter(Intent.ACTION_SCREEN_OFF),Context.RECEIVER_NOT_EXPORTED);
  else getContext().registerReceiver(off,new IntentFilter(Intent.ACTION_SCREEN_OFF));
  registered=true;
  if(style.duration(240)>0){setAlpha(0f);setTranslationY(-10*scale);animate().alpha(1).translationY(0).setDuration(style.duration(240)).setInterpolator(new DecelerateInterpolator()).start();}
 }
 protected void onDraw(Canvas c){
  c.save();c.scale(scale,scale);art.card(c,style,mode,title,subtitle,fraction);c.restore();
 }
}
