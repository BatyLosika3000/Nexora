package local.phonebridge;

import android.animation.ValueAnimator;
import android.app.*;
import android.content.*;
import android.database.ContentObserver;
import android.graphics.*;
import android.net.Uri;
import android.os.*;
import android.provider.*;
import android.view.*;
import android.view.animation.*;
import android.widget.Toast;
import org.json.JSONObject;
import android.animation.Animator;
import android.animation.AnimatorListenerAdapter;

final class CameraDrop extends View {
 private static final Handler ui=new Handler(Looper.getMainLooper());
 private static CameraDrop current;
 private final WindowManager wm;
 private final WindowManager.LayoutParams params;
 private final Paint p=new Paint(Paint.ANTI_ALIAS_FLAG);
 private final RectF rect=new RectF();
 private final Path transportPath=new Path();
 private final String id;
 private final float density;
 private final Palette palette;
 private final int cx,cy,radius,statusBarBottom;
 private float fill, expansion,targetFill;
 private boolean done,attached,unread,linkItem,compact,collapsing;
 private String name="",channel="";
 private ValueAnimator progress,expand;
 private Banner bannerView;
 private boolean watchingFiles;
 private final Runnable missingCheck=()->DropInbox.checkMissing(getContext());
 private final ContentObserver filesObserver=new ContentObserver(ui){
  public void onChange(boolean selfChange){ui.removeCallbacks(missingCheck);ui.postDelayed(missingCheck,450);}
 };
 private final Runnable timeout=()->{Context c=getContext();remove();refreshUnread(c,false);};
 private final Runnable collapse=()->collapseCard();
 private final BroadcastReceiver screen=new BroadcastReceiver(){
  public void onReceive(Context c,Intent i){remove();}
 };
 private boolean registered;
 private int dp(float v){return Math.round(v*density);}
 static boolean allowed(Context c){
  return Settings.canDrawOverlays(c)&&Personal.prefs.getBoolean("camera_drop",true);
 }
 static boolean awake(Context c){
  return c.getSystemService(PowerManager.class).isInteractive()&&!c.getSystemService(KeyguardManager.class).isKeyguardLocked();
 }
 static void adjust(Activity a){
  android.widget.LinearLayout layout=new android.widget.LinearLayout(a);
  layout.setOrientation(1);layout.setPadding(42,24,42,12);
  String[] keys={"camera_y","camera_radius"};
  String[] titles={Lang.t("Сдвиг вниз"),Lang.t("Изменение радиуса")};
  android.widget.SeekBar[] bars=new android.widget.SeekBar[2];
  for(int i=0;i<2;i++){
   final int k=i;
   android.widget.TextView label=new android.widget.TextView(a);layout.addView(label);
   android.widget.SeekBar bar=new android.widget.SeekBar(a);layout.addView(bar);bars[i]=bar;
   bar.setMax(i==0?32:16);
   bar.setOnSeekBarChangeListener(new android.widget.SeekBar.OnSeekBarChangeListener(){
    public void onStartTrackingTouch(android.widget.SeekBar b){}
    public void onStopTrackingTouch(android.widget.SeekBar b){}
    public void onProgressChanged(android.widget.SeekBar b,int v,boolean user){label.setText(titles[k]+" · "+(v-8)+" dp");}
   });
   int val=Personal.prefs.getInt(keys[i],0);bar.setProgress(8+val);label.setText(titles[i]+" · "+val+" dp");
  }
  new AlertDialog.Builder(a).setTitle(Lang.t("Кольцо камеры")).setView(layout)
   .setPositiveButton(Lang.t("Применить"),(d,w)->{
    Personal.prefs.edit().putInt(keys[0],bars[0].getProgress()-8).putInt(keys[1],bars[1].getProgress()-8).apply();
    preview(a);
   }).setNeutralButton(Lang.t("Сбросить"),(d,w)->{Personal.prefs.edit().remove(keys[0]).remove(keys[1]).apply();preview(a);})
   .setNegativeButton(Lang.t("Отмена"),null).show();
 }
 static void preview(Activity a){
  if(!Settings.canDrawOverlays(a)){
   try{a.startActivity(new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION,Uri.parse("package:"+a.getPackageName())));}
   catch(Exception ex){Toast.makeText(a,Lang.t("Разреши показ поверх других приложений в настройках"),1).show();}
   return;
  }
  if(!allowed(a)){Toast.makeText(a,Lang.t("Включи обводку камеры"),0).show();return;}
  if(current!=null&&!current.done&&!current.id.startsWith("preview-"))return;
  String id="preview-"+SystemClock.uptimeMillis();
  start(a.getApplicationContext(),id,"wifi");
  for(int n=1;n<=20;n++){final int step=n;ui.postDelayed(()->{
   if(current==null||!id.equals(current.id))return;
   if(step==20)finish(id,Lang.t("Предпросмотр"),true);else current.move(step/20f);
  },n*90L);}
 }
 static void stop(){if(current!=null)current.remove();}
 static void start(Context c,String key,String transport){
  ui.post(()->{
   stop();
   try{
    if(!allowed(c)||!awake(c))return;
    current=new CameraDrop(c,key);
    current.channel=validTransport(transport);
    current.show();
   }catch(RuntimeException e){stop();android.util.Log.w("PhoneBridgeDrop","Overlay unavailable",e);}
  });
 }
 static void update(String key,int percent){
  ui.post(()->{if(current!=null&&key.equals(current.id)&&!current.done)current.move(Math.min(99,percent)/100f);});
 }
 static void refreshUnread(Context context,boolean banner){
  Context c=context.getApplicationContext();
  ui.post(()->{
   if(!awake(c)||!allowed(c)||!c.getSharedPreferences("pb",0).getBoolean("automatic",false))return;
   JSONObject e=DropInbox.newestUnread(c);
   if(current!=null&&!current.done)return;
   if(e==null){if(current!=null&&current.unread)current.remove();return;}
   String id=e.optString("ID");
   if(current!=null&&current.unread&&id.equals(current.id))return;
   stop();
   try{
    CameraDrop v=new CameraDrop(c,id);current=v;v.show();
    v.showUnread(e,banner);
   }catch(RuntimeException ex){stop();}
  });
 }
 static void finish(String key,String file,boolean ok){
  ui.post(()->{
   CameraDrop v=current;
   if(ok){
    Context c=v!=null?v.getContext():Hotspot.instance;
    if(v!=null&&key.equals(v.id)&&!v.done&&awake(v.getContext())&&allowed(v.getContext())){
     // Keep the SAME ring window throughout progress, success and collapse.
     if(key.startsWith("preview-")){
      v.showPreview(file);return;
     }
     JSONObject e=DropInbox.find(c,key);
     if(e!=null&&e.optBoolean("Unread")){v.showUnread(e,true);return;}
    }
    if(v!=null&&key.equals(v.id)&&!v.done)v.remove();
    if(c!=null&&!key.startsWith("preview-"))refreshUnread(c,true);
    return;
   }
   if(v==null||!key.equals(v.id))return;
   if(!awake(v.getContext())||!allowed(v.getContext())){v.remove();return;}
   v.drawResult(true,false);
  });
 }
 void showPreview(String file){
  unread=true;name=file;channel="wifi";
  setContentDescription(Lang.t("Предпросмотр уведомления"));
  setOnClickListener(view->{if(awake(getContext())&&openFolder(getContext()))remove();});
  drawResult(false,true);expandCard();setTouchable(true);
  ui.postDelayed(collapse,6000);ui.postDelayed(timeout,10500);
 }
 void showUnread(JSONObject e,boolean banner){
  unread=true;linkItem="link".equals(e.optString("Kind"));name=e.optString("Name");String position=DropInbox.videoTime(e);if(linkItem&&!position.isEmpty())name=position+" · "+name;channel=validTransport(e.optString("Channel"));
  ui.removeCallbacks(timeout);
  setContentDescription(linkItem?Lang.t("Непросмотренная ссылка"):Lang.t("Непросмотренные файлы"));
  setOnClickListener(view->{
   if(!awake(getContext()))return;
   boolean ok=linkItem?DropInbox.openLink(getContext(),e):openFolder(getContext());
   if(ok){remove();DropInbox.markViewed(getContext(),id);}
  });
  if(banner){drawResult(false,true);expandCard();ui.postDelayed(collapse,6000);}
  else{
   done=true;reveal=fill=targetFill=1;
   if(progress!=null)progress.cancel();
   compactNow();
  }
  setTouchable(true);
  if(attached)watchFiles();
 }
 private void watchFiles(){
  if(!watchingFiles&&Build.VERSION.SDK_INT>=29){
   try{
    getContext().getContentResolver().registerContentObserver(MediaStore.Downloads.EXTERNAL_CONTENT_URI,true,filesObserver);
    watchingFiles=true;
    getContext().getContentResolver().registerContentObserver(MediaStore.Files.getContentUri("external"),true,filesObserver);
   }catch(RuntimeException ignored){}
  }
  ui.removeCallbacks(missingCheck);ui.postDelayed(missingCheck,500);
 }
 void setTouchable(boolean on){
  if(on)params.flags&=~WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE;
  else params.flags|=WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE;
  try{wm.updateViewLayout(this,params);}catch(RuntimeException e){remove();}
 }
 private boolean addBanner(){
  if(bannerView!=null)return true;
  Banner card=new Banner(getContext());
  int w=Math.min(dp(310),getResources().getDisplayMetrics().widthPixels-dp(16));
  WindowManager.LayoutParams bp=new WindowManager.LayoutParams(w,dp(66),
   WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
   WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE|WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN|WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL,
   PixelFormat.TRANSLUCENT);
  bp.gravity=Gravity.TOP|Gravity.CENTER_HORIZONTAL;bp.x=cx;bp.y=Math.max(statusBarBottom,cy+radius+dp(8));
  bp.layoutInDisplayCutoutMode=params.layoutInDisplayCutoutMode;
  if(Build.VERSION.SDK_INT>=30)bp.setFitInsetsTypes(0);
  bp.setTitle(Lang.t("Nexora · Получено"));
  card.setContentDescription(getContentDescription());
  card.setOnClickListener(view->performClick());
  try{wm.addView(card,bp);bannerView=card;return true;}catch(RuntimeException e){return false;}
 }
 private void removeBanner(){
  Banner card=bannerView;bannerView=null;
  if(card!=null)try{wm.removeViewImmediate(card);}catch(RuntimeException ignored){}
 }
 private void redraw(){
  invalidate();if(bannerView!=null)bannerView.invalidate();
 }
 void expandCard(){
  if(!addBanner()){compactNow();return;}
  if(expand!=null)expand.cancel();
  expand=ValueAnimator.ofFloat(expansion,1);expand.setDuration(440);expand.setStartDelay(160);
  expand.setInterpolator(new PathInterpolator(.2f,0f,.15f,1f));
  expand.addUpdateListener(a->{expansion=(float)a.getAnimatedValue();redraw();});
  expand.start();
 }
 void collapseCard(){
  if(!attached||!unread||compact)return;
  collapsing=true;
  if(expand!=null)expand.cancel();
  expand=ValueAnimator.ofFloat(expansion,0);expand.setDuration(420);
  expand.setInterpolator(new PathInterpolator(.4f,0f,.2f,1f));
  expand.addUpdateListener(a->{expansion=(float)a.getAnimatedValue();redraw();});
  expand.addListener(new AnimatorListenerAdapter(){boolean cancelled;public void onAnimationCancel(Animator a){cancelled=true;}public void onAnimationEnd(Animator a){if(!cancelled&&attached)compactNow();}});
  expand.start();
 }
 void compactNow(){
  if(progress!=null)progress.cancel();if(glyph!=null)glyph.cancel();
  compact=true;expansion=0;fill=targetFill=1;reveal=1;
  removeBanner();
  // Do not resize or relocate the ring window here.
  invalidate();
 }
 CameraDrop(Context c,String key){
  super(c);palette=BridgeStyle.palette(c);id=key;density=getResources().getDisplayMetrics().density;
  wm=c.getSystemService(WindowManager.class);
  int width=getResources().getDisplayMetrics().widthPixels;
  int x=width/2,y=dp(15),rad=dp(11);
  int status=dp(28);
  int statusRes=getResources().getIdentifier("status_bar_height","dimen","android");
  if(statusRes!=0)status=Math.max(status,getResources().getDimensionPixelSize(statusRes));
  if(Build.VERSION.SDK_INT>=30){
   WindowMetrics metrics=wm.getMaximumWindowMetrics();
   width=metrics.getBounds().width();x=width/2;
   status=Math.max(status,metrics.getWindowInsets().getInsetsIgnoringVisibility(WindowInsets.Type.statusBars()|WindowInsets.Type.displayCutout()).top);
   DisplayCutout cut=metrics.getWindowInsets().getDisplayCutout();
   if(cut!=null){
    Rect b=cut.getBoundingRectTop();
    if(!b.isEmpty()&&b.width()<width/3){
     x=b.centerX();y=b.centerY();
     rad=Math.max(dp(10),Math.min(dp(19),Math.max(b.width(),b.height())/2+dp(2)));
    }
   }
  }
  rad=Math.max(dp(6),rad+dp(Personal.prefs.getInt("camera_radius",0)));
  cx=x-width/2;cy=Math.max(rad+dp(2),y+dp(Personal.prefs.getInt("camera_y",0)));radius=rad;statusBarBottom=status;
  params=new WindowManager.LayoutParams(compactWidth(),compactHeight(),
   WindowManager.LayoutParams.TYPE_APPLICATION_OVERLAY,
   WindowManager.LayoutParams.FLAG_NOT_FOCUSABLE|WindowManager.LayoutParams.FLAG_NOT_TOUCHABLE|
   WindowManager.LayoutParams.FLAG_LAYOUT_IN_SCREEN|WindowManager.LayoutParams.FLAG_NOT_TOUCH_MODAL,
   PixelFormat.TRANSLUCENT);
  params.gravity=Gravity.TOP|Gravity.CENTER_HORIZONTAL;params.x=cx;
  params.layoutInDisplayCutoutMode=Build.VERSION.SDK_INT>=30?3:1;
  if(Build.VERSION.SDK_INT>=30)params.setFitInsetsTypes(0);
  params.setTitle("Nexora");
 }
 void show(){
  wm.addView(this,params);attached=true;
  if(Build.VERSION.SDK_INT>=33)getContext().registerReceiver(screen,new IntentFilter(Intent.ACTION_SCREEN_OFF),Context.RECEIVER_NOT_EXPORTED);else getContext().registerReceiver(screen,new IntentFilter(Intent.ACTION_SCREEN_OFF));registered=true;
  move(0);
 }
 void remove(){
  if(current==this)current=null;
  animate().cancel();
  ui.removeCallbacks(timeout);ui.removeCallbacks(collapse);ui.removeCallbacks(missingCheck);
  if(watchingFiles)try{getContext().getContentResolver().unregisterContentObserver(filesObserver);}catch(RuntimeException ignored){}
  watchingFiles=false;removeBanner();
  if(glyph!=null)glyph.cancel();if(progress!=null)progress.cancel();if(expand!=null)expand.cancel();
  if(registered)try{getContext().unregisterReceiver(screen);}catch(Exception ignored){}
  registered=false;
  if(attached)try{wm.removeViewImmediate(this);}catch(Exception ignored){}
  attached=false;
 }
 void move(float to){
  ui.removeCallbacks(timeout);ui.postDelayed(timeout,120000);
  if(to<=targetFill)return;
  targetFill=to;
  if(progress!=null)progress.cancel();
  progress=ValueAnimator.ofFloat(fill,to);progress.setDuration(160);
  progress.setInterpolator(new DecelerateInterpolator());
  progress.addUpdateListener(a->{fill=(float)a.getAnimatedValue();invalidate();});progress.start();
 }
 private ValueAnimator glyph;
 private float reveal;
 private boolean failed;
 private void drawResult(boolean error,boolean card){
  failed=error;done=true;reveal=0;move(1);ui.removeCallbacks(timeout);
  glyph=ValueAnimator.ofFloat(0,1);glyph.setDuration(500);glyph.setInterpolator(new LinearInterpolator());
  glyph.addUpdateListener(a->{reveal=(float)a.getAnimatedValue();invalidate();});glyph.start();
  if(!card){
   animate().alpha(0f).setStartDelay(1250).setDuration(240).start();
   ui.postDelayed(timeout,1550);
  }
 }
 private float eased(float n){float a=1-Math.max(0,Math.min(1,n));return 1-a*a*a;}
 private void mark(Canvas canvas,float x,float y,float a){
  if(a<=0||reveal<=0)return;
  float t=eased(reveal/.65f);
  canvas.save();canvas.translate(x,y-dp(16)*(1-t));float scale=.62f+.38f*t+.055f*(float)Math.sin(reveal*Math.PI);
  canvas.scale(scale,scale);
  int alpha=Math.round(255*a*t);
  p.setStyle(Paint.Style.FILL);p.setColor(palette.surface);p.setAlpha(alpha);canvas.drawCircle(0,0,dp(17),p);
  p.setStyle(Paint.Style.STROKE);p.setStrokeWidth(3.2f*density);p.setStrokeCap(Paint.Cap.ROUND);
  p.setColor(failed?palette.error:palette.success);p.setAlpha(alpha);
  float q=eased((reveal-.22f)/.34f),r=eased((reveal-.49f)/.51f);
  if(failed){
   if(q>0)canvas.drawLine(-dp(5),-dp(5),(-5+10*q)*density,(-5+10*q)*density,p);
   if(r>0)canvas.drawLine(dp(5),-dp(5),(5-10*r)*density,(-5+10*r)*density,p);
  }else{
   if(q>0)canvas.drawLine(-dp(7),0,(-7+5*q)*density,5*q*density,p);
   if(r>0)canvas.drawLine(-dp(2),dp(5),(-2+10*r)*density,(5-11*r)*density,p);
  }
  p.setAlpha(255);p.setStyle(Paint.Style.FILL);canvas.restore();
 }
 static void dismiss(String key){
  ui.post(()->{if(current!=null&&key.equals(current.id)&&!current.done){Context c=current.getContext();current.remove();refreshUnread(c,false);}});
 }
 // The persistent unread island reserves a generous but small touch target.
 // The camera centre and ring radius remain unchanged by the target size.
 private int compactWidth(){return Math.max(dp(148),2*(radius+dp(42)));}
 // Overlay windows cannot receive touches through the system status bar.
 // Keep a full 48dp invisible interactive row below it. Only unread
 // items use this touchable area; incoming transfers remain non-touchable.
 private int compactActionTop(){return Math.max(statusBarBottom,cy+radius+dp(4));}
 private int compactHeight(){return compactActionTop()+dp(48);}
 private static String validTransport(String v){return "wifi".equals(v)||"bluetooth".equals(v)?v:"";}
 private void drawTransport(Canvas c,float x,float y,float opacity){
  if(channel.isEmpty()||opacity<=0)return;
  c.save();c.translate(x,y);c.scale(density,density);
  p.setStyle(Paint.Style.FILL);
  int alpha=Math.round(255*Math.min(1,opacity));
  p.setColor(palette.surface);p.setAlpha(alpha);c.drawCircle(0,0,10,p);
  p.setColor(palette.accent);p.setAlpha(alpha);p.setStyle(Paint.Style.STROKE);p.setStrokeWidth(1.65f);
  p.setStrokeCap(Paint.Cap.ROUND);p.setStrokeJoin(Paint.Join.ROUND);
  if("bluetooth".equals(channel)){
   transportPath.reset();transportPath.moveTo(-4,-4);transportPath.lineTo(4,4);
   transportPath.lineTo(0,7);transportPath.lineTo(0,-7);transportPath.lineTo(4,-4);transportPath.lineTo(-4,4);
   c.drawPath(transportPath,p);
  }else{
   rect.set(-8,-4,8,12);c.drawArc(rect,225,90,false,p);
   rect.set(-4.6f,-.6f,4.6f,8.6f);c.drawArc(rect,225,90,false,p);
   p.setStyle(Paint.Style.FILL);c.drawCircle(0,4,1.4f,p);
  }
  p.setAlpha(255);p.setStyle(Paint.Style.FILL);c.restore();
 }
 private int mixColor(int a,int b,float t){
  t=Math.max(0,Math.min(1,t));
  return Color.argb(255,Math.round(Color.red(a)+(Color.red(b)-Color.red(a))*t),Math.round(Color.green(a)+(Color.green(b)-Color.green(a))*t),Math.round(Color.blue(a)+(Color.blue(b)-Color.blue(a))*t));
 }
 protected void onDraw(Canvas c){
  float x=getWidth()/2f,r=radius;
  p.setStyle(Paint.Style.STROKE);p.setStrokeCap(Paint.Cap.ROUND);p.setStrokeWidth(2.6f*density);
  p.setColor((0x88000000|(palette.outline&0xffffff)));c.drawCircle(x,cy,r,p);
  float tint=done?eased(reveal):0;
  int light=mixColor(palette.accent,failed?palette.error:palette.success,tint);
  int dark=mixColor(Palette.mix(palette.accent,palette.ink,.40),failed?palette.error:Palette.mix(palette.success,palette.surface,.15),tint);
  p.setShader(new LinearGradient(x-r,cy-r,x+r,cy+r,light,dark,Shader.TileMode.CLAMP));
  rect.set(x-r,cy-r,x+r,cy+r);c.drawArc(rect,-90,Math.max(4,360*fill),false,p);
  p.setShader(null);
  if(unread&&compact)return;
  if(!done||unread)drawTransport(c,x-r-dp(13),cy,collapsing?expansion:1f);
  if(done&&expansion<1&&!collapsing)mark(c,x,cy+r+dp(25),1-expansion);
 }
 // Notification has its own fixed-size surface; it animates around its top
 // centre while the independent camera ring never changes window geometry.
 private final class Banner extends View {
  private final Paint bp=new Paint(Paint.ANTI_ALIAS_FLAG);
  Banner(Context c){super(c);}
  protected void onDraw(Canvas c){
   float t=Math.max(0,Math.min(1,expansion));
   if(t<=0)return;
   float x=getWidth()/2f;
   c.save();
   float half=x*(.16f+.84f*t),height=dp(62)*t;
   RectF bounds=new RectF(x-half,0,x+half,height);
   float round=Math.min(dp(22),height*.5f);
   Path contour=new Path();contour.addRoundRect(bounds,round,round,Path.Direction.CW);
   bp.setStyle(Paint.Style.FILL);bp.setShader(new LinearGradient(0,0,0,Math.max(1,height),palette.raised,palette.surface,Shader.TileMode.CLAMP));bp.setAlpha(255);
   c.drawPath(contour,bp);bp.setShader(null);
   bp.setColor(palette.outline);bp.setStyle(Paint.Style.STROKE);bp.setStrokeWidth(dp(1));c.drawPath(contour,bp);bp.setStyle(Paint.Style.FILL);
   c.clipPath(contour);
   float q=Math.max(0,Math.min(1,(t-.30f)/.70f));
   int a=Math.round(255*q*q*(3-2*q));
   bp.setColor(palette.success);bp.setAlpha(a);c.drawCircle(dp(30),dp(31),dp(16),bp);
   bp.setColor(palette.light?0xffffffff:palette.surface);bp.setAlpha(a);
   if(linkItem){
    c.save();c.translate(dp(30),dp(31));c.rotate(-42);bp.setStyle(Paint.Style.STROKE);bp.setStrokeWidth(dp(2));
    c.drawRoundRect(-dp(11),-dp(5),dp(1),dp(5),dp(5),dp(5),bp);
    c.drawRoundRect(-dp(1),-dp(5),dp(11),dp(5),dp(5),dp(5),bp);
    bp.setStyle(Paint.Style.FILL);c.restore();
   }else{
    c.drawRoundRect(dp(21),dp(26),dp(39),dp(38),dp(2),dp(2),bp);
    c.drawRoundRect(dp(21),dp(24),dp(29),dp(30),dp(2),dp(2),bp);
   }
   bp.setColor(palette.ink);bp.setAlpha(a);bp.setTextSize(dp(14));bp.setFakeBoldText(true);
   String title=id.startsWith("preview-")?Lang.t("Предпросмотр"):linkItem?Lang.t("Ссылка получена"):Lang.t("Файл получен");
   c.drawText(title,dp(55),dp(25),bp);bp.setFakeBoldText(false);
   bp.setTextSize(dp(12));bp.setColor(palette.muted);bp.setAlpha(a);
   String line=id.startsWith("preview-")?Lang.t("Открыть папку PhoneBridge"):name;
   int count=bp.breakText(line,true,Math.max(1,getWidth()-dp(95)),null);
   c.drawText(count<line.length()?line.substring(0,count)+"…":line,dp(55),dp(44),bp);
   bp.setTextSize(dp(22));c.drawText("›",getWidth()-dp(25),dp(38),bp);c.restore();
  }
 }
 static void backgroundSettings(Activity a){
  String pkg=a.getPackageName();
  Intent permissions=new Intent("miui.intent.action.APP_PERM_EDITOR")
    .setPackage("com.miui.securitycenter").putExtra("extra_pkgname",pkg);
  try{a.startActivity(permissions);return;}catch(RuntimeException ignored){}
  try{a.startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+pkg)));}
  catch(RuntimeException ignored){Toast.makeText(a,Lang.t("Настройки → Приложения → Nexora → Другие разрешения"),1).show();}
 }
 private static final String[] MANAGERS={"com.mi.android.globalFileexplorer","com.android.fileexplorer"};
 static boolean openFolder(Context c){
  {
   String pkg=MANAGERS[0];
   String docId="primary:Download/PhoneBridge";
   String provider="com.android.externalstorage.documents";
   Uri folder=DocumentsContract.buildDocumentUri(provider,docId);
   Uri target=FolderInfo.location();
   String path=FolderInfo.path();
   Intent intent=new Intent("miui.intent.action.OPEN").setPackage(pkg)
    .setDataAndType(target,DocumentsContract.Document.MIME_TYPE_DIR)
    .putExtra(DocumentsContract.EXTRA_INITIAL_URI,folder)
    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
   // Keep the full path parameters tested with MIUI 14.
   for(String k:new String[]{"path","file_path","folder_path","current_directory","initial_directory","start_path","android.intent.extra.LOCAL_PATH"})intent.putExtra(k,path);
   intent.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION);
   try{
    android.content.pm.ResolveInfo matched=c.getPackageManager().resolveActivity(intent,android.content.pm.PackageManager.MATCH_DEFAULT_ONLY);
    if(matched!=null&&matched.activityInfo!=null&&matched.activityInfo.exported
      &&pkg.equals(matched.activityInfo.packageName)
      &&"com.android.fileexplorer.activity.FileActivity".equals(matched.activityInfo.name)){
     intent.setClassName(pkg,matched.activityInfo.name);
     c.startActivity(intent);
     android.util.Log.i("PhoneBridgeFolder",Lang.t("Xiaomi: полный путь"));
     DropInbox.markFilesViewed(c);
     return true;
    }
    android.util.Log.i("PhoneBridgeFolder",Lang.t("нет обработчика MIUI OPEN"));
   }catch(RuntimeException e){android.util.Log.i("PhoneBridgeFolder",Lang.t("ошибка Xiaomi · ")+e.getClass().getSimpleName());}
  }
  // Some releases expose only a launcher activity, with no directory handler.
  for(String pkg:MANAGERS){
   try{
    Intent launch=c.getPackageManager().getLaunchIntentForPackage(pkg);
    if(launch==null||launch.getComponent()==null||!pkg.equals(launch.getComponent().getPackageName()))continue;
    launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK);
    c.startActivity(launch);
    android.util.Log.i("PhoneBridgeFolder",Lang.t("запрошен главный экран Проводника Xiaomi"));
    Toast.makeText(c,Lang.t("Внутренняя память → Download → PhoneBridge"),Toast.LENGTH_LONG).show();
    return true;
   }catch(RuntimeException ex){android.util.Log.w("PhoneBridgeFolder",pkg+" "+ex.getClass().getSimpleName());}
  }
  android.util.Log.i("PhoneBridgeFolder",Lang.t("не удалось запустить Проводник"));
  Toast.makeText(c,Lang.t("Не удалось запустить Проводник Xiaomi. Проверь приложение и разрешения MIUI."),Toast.LENGTH_LONG).show();
  return false;
 }
}
