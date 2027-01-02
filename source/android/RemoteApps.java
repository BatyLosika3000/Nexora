package local.phonebridge;

import android.app.*;
import android.graphics.*;
import android.os.*;
import android.view.*;
import android.widget.*;
import android.text.InputFilter;
import org.json.JSONException;

// Keep the original internal activity name for upgrade compatibility.
public final class RemoteApps extends Activity {
 BridgeStyle ui;
 RemoteLink link;
 Surface surface;
 TextView status;
 LinearLayout pad;
 LinearLayout header; HorizontalScrollView toolbar;int systemFlags;boolean full;
 LinearLayout root,side;
 boolean landscape,portraitPad;
 final Runnable singleTap=()->{if(this.gestures!=null)this.gestures.flush();};
 final Runnable keepPressed=new Runnable(){
  public void run(){
   if(gestures.mode!=PadMotion.DRAG||link==null||surface.frame==null)return;
   send("hold","",px,py);touch.postDelayed(this,350);
  }
 };
 void dragState(boolean on){
  touch.removeCallbacks(keepPressed);
  if(on)touch.postDelayed(keepPressed,350);
  touch.setText(on?t("ЛКМ зажата","Dragging"):t("Тачпад","Touchpad"));
  touch.setTextColor(on?ui.palette.onAccent:ui.MUTED);
  touch.setBackground(on?ui.shape(ui.ACCENT,20):ui.material(ui.palette.field,ui.BASE,20,true));
  touch.setActivated(on);
 }
 final class Trackpad extends TextView{
  final Paint ink=new Paint(Paint.ANTI_ALIAS_FLAG);
  float lastX,lastY;
  Trackpad(){super(RemoteApps.this);setGravity(Gravity.CENTER);setTypeface(Typeface.create("sans-serif-medium",Typeface.NORMAL));setLetterSpacing(.035f);}
  void track(MotionEvent event){
   int a=event.getActionMasked();
   setPressed(a!=MotionEvent.ACTION_UP&&a!=MotionEvent.ACTION_CANCEL);
   lastX=event.getX();lastY=event.getY();invalidate();
  }
  protected void onDraw(Canvas c){
   float w=getWidth(),h=getHeight(),step=ui.dp(14);
   ink.setColor(isActivated()?ui.palette.onAccent:ui.ACCENT);ink.setAlpha(48);
   for(float x=w/2;x<w-ui.dp(12);x+=step)for(float y=h/2;y<h-ui.dp(12);y+=step){
    if(y-h/2<ui.dp(20)&&x-w/2<ui.dp(62))continue;
    c.drawCircle(x,y,1.8f,ink);if(x>w/2)c.drawCircle(w-x,y,1.8f,ink);
    if(y>h/2){c.drawCircle(x,h-y,1.8f,ink);if(x>w/2)c.drawCircle(w-x,h-y,1.8f,ink);}
   }
   if(surface.zoom>1.01f&&h>ui.dp(85)){
    ink.setAlpha(220);ink.setTextAlign(Paint.Align.CENTER);ink.setTextSize(ui.dp(12));
    c.drawText(Math.round(surface.zoom*100)+"%",w/2,h/2+ui.dp(25),ink);
   }
   if(isPressed()){
    ink.setAlpha(42);c.drawCircle(lastX,lastY,ui.dp(18),ink);
    ink.setAlpha(235);c.drawCircle(lastX,lastY,ui.dp(5),ink);
   }
   super.onDraw(c);
  }
 }
 boolean applyPatch(Bitmap part,int x,int y){
  Bitmap base=surface.frame;
  if(base==null||!base.isMutable()||x<0||y<0||x>base.getWidth()-part.getWidth()||y>base.getHeight()-part.getHeight())return false;
  new Canvas(base).drawBitmap(part,null,new Rect(x,y,x+part.getWidth(),y+part.getHeight()),null);
  surface.postInvalidateOnAnimation();return true;
 }

 Trackpad touch;View padButton;
 PadMotion gestures;
 int sideWidth;
 void fullscreen(boolean on){
  full=on;layoutPanels();
  if(on)Toast.makeText(this,t("Назад — вернуть панель","Back restores controls"),Toast.LENGTH_SHORT).show();
 }
 public void onBackPressed(){if(full)fullscreen(false);else super.onBackPressed();}
 void fit(){
  if(!landscape||full||root.getWidth()<1)return;
  float ratio=surface.frame==null?16f/9:surface.frame.getWidth()/(float)surface.frame.getHeight();
  int w=PadMotion.sideWidth(root.getWidth()-root.getPaddingLeft()-root.getPaddingRight(),
   root.getHeight()-root.getPaddingTop()-root.getPaddingBottom(),ratio,ui.dp(154),ui.dp(248));
  if(w>0&&w!=sideWidth){sideWidth=w;side.setLayoutParams(new LinearLayout.LayoutParams(w,-1));}
 }
 void layoutPanels(){
  gestures.cancel();
  landscape=getResources().getConfiguration().orientation==2;
  padButton.setVisibility(landscape?View.GONE:View.VISIBLE);side.removeAllViews();root.removeAllViews();sideWidth=0;
  root.setOrientation(landscape?LinearLayout.HORIZONTAL:LinearLayout.VERTICAL);
  getWindow().getDecorView().setSystemUiVisibility((full||landscape)?
   systemFlags|View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY|View.SYSTEM_UI_FLAG_FULLSCREEN|View.SYSTEM_UI_FLAG_HIDE_NAVIGATION:systemFlags);
  if(full){root.addView(surface,-1,-1);return;}
  LinearLayout.LayoutParams box=(LinearLayout.LayoutParams)touch.getLayoutParams();
  box.height=landscape?0:ui.dp(132);box.weight=landscape?1:0;touch.setLayoutParams(box);
  pad.setVisibility(landscape||portraitPad?View.VISIBLE:View.GONE);
  status.setTextSize(landscape?12:15);status.setMaxLines(2);status.setEllipsize(android.text.TextUtils.TruncateAt.END);
  if(landscape){
   root.addView(surface,new LinearLayout.LayoutParams(0,-1,1));
   root.addView(side,ui.dp(154),-1);side.addView(header,-1,-2);
   side.addView(pad,new LinearLayout.LayoutParams(-1,0,1));side.addView(toolbar,-1,-2);
   root.post(this::fit);
  }else{
   root.addView(header,-1,-2);
   root.addView(surface,new LinearLayout.LayoutParams(-1,0,1));
   root.addView(pad,-1,-2);root.addView(toolbar,-1,-2);
  }
  toolbar.scrollTo(0,0);
 }
 public void onConfigurationChanged(android.content.res.Configuration config){
  super.onConfigurationChanged(config);if(gestures!=null&&padButton!=null)layoutPanels();
 }
 int px=5000,py=5000;
 long localUntil;
 void remotePointer(int x,int y,long request){
  if(request>=localUntil&&gestures.lastTap<0&&gestures.mode==0&&(px!=x||py!=y)){px=x;py=y;surface.invalidate();}
 }
 void pointer(String op,int x,int y){
  if(surface.frame==null)return;
  px=Math.max(0,Math.min(9999,x));py=Math.max(0,Math.min(9999,y));
  localUntil=SystemClock.elapsedRealtime()+160;
  surface.postInvalidateOnAnimation();send(op,"",px,py);
 }
 void togglePad(){
  if(landscape){fullscreen(true);return;}
  portraitPad=!portraitPad;pad.setVisibility(portraitPad?View.VISIBLE:View.GONE);
 }
 void addPad(){
  pad=ui.column();pad.setBackgroundColor(ui.PAPER);
  touch=new Trackpad();touch.setGravity(Gravity.CENTER);touch.setTextColor(ui.MUTED);
  dragState(false);touch.setTextSize(13);
  touch.setText(t("Тачпад","Touchpad"));
  LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,ui.dp(132));lp.setMargins(ui.dp(7),ui.dp(4),ui.dp(7),ui.dp(4));pad.addView(touch,lp);
  LinearLayout controls=new LinearLayout(this);controls.setGravity(Gravity.CENTER);pad.addView(controls,-1,-2);
  button(controls,t("ЛКМ","Left"),()->pointer("click",px,py));
  button(controls,t("ПКМ","Right"),()->pointer("right",px,py));
  for(int i=0;i<2;i++){
   View v=controls.getChildAt(i);LinearLayout.LayoutParams p=(LinearLayout.LayoutParams)v.getLayoutParams();
   p.width=0;p.weight=1;v.setLayoutParams(p);
  }
  gestures=new PadMotion((op,x,y)->{
   if("pending".equals(op)){
    touch.removeCallbacks(singleTap);touch.postDelayed(singleTap,PadMotion.TAP_WINDOW);return;
   }
   if("up".equals(op))dragState(false);
   if(surface.frame==null)return;
   if("down".equals(op)){dragState(true);touch.performHapticFeedback(HapticFeedbackConstants.VIRTUAL_KEY);}
   if("zoom".equals(op)){surface.adjust(x);return;}
   if("move".equals(op)||"drag".equals(op)){
    float speed=(float)Math.hypot(x,y);
    float gain=(16+Math.min(42,speed*3))/Math.max(1,surface.zoom);
    float aspect=(float)surface.frame.getWidth()/surface.frame.getHeight();
    pointer(op,px+Math.round(x*gain),py+Math.round(y*gain*aspect));
   }else pointer(op,px,py);
  });
  touch.setOnTouchListener((v,e)->{
   touch.track(e);
   int n=e.getPointerCount(),action=e.getActionMasked();
   if(n>2||surface.frame==null){gestures.cancel();return true;}
   float density=getResources().getDisplayMetrics().density;
   float x=e.getX()/density,y=e.getY()/density,dist=0;
   if(n==2){
    float bx=e.getX(1)/density,by=e.getY(1)/density;
    dist=(float)Math.hypot(bx-x,by-y);x=(x+bx)/2;y=(y+by)/2;
   }
   long time=e.getEventTime();
   switch(action){
    case MotionEvent.ACTION_DOWN: touch.removeCallbacks(singleTap);gestures.down(x,y,time);break;
    case MotionEvent.ACTION_POINTER_DOWN: gestures.pair(x,y,dist);break;
    case MotionEvent.ACTION_MOVE: gestures.move(x,y,dist);break;
    case MotionEvent.ACTION_POINTER_UP: gestures.liftPair(time);break;
    case MotionEvent.ACTION_UP: gestures.up(x,y,time);break;
    case MotionEvent.ACTION_CANCEL: gestures.cancel();break;
   }
   return true;
  });
 }

 String t(String ru,String en){return Lang.english()?en:ru;}
 void button(LinearLayout row,String text,Runnable action){
  Button b=new Button(this);b.setText(text);b.setTextColor(ui.INK);b.setAllCaps(false);
  boolean primary=text.equals("ЛКМ")||text.equals("Left");
  b.setTypeface(Typeface.create("sans-serif-medium",Typeface.NORMAL));b.setTextSize(text.length()==1?18:13);
  b.setTextColor(primary?ui.palette.onAccent:ui.INK);b.setSingleLine(true);b.setPadding(ui.dp(10),0,ui.dp(10),0);
  b.setMinWidth(ui.dp(44));b.setMinimumWidth(ui.dp(44));
  b.setBackground(new android.graphics.drawable.RippleDrawable(android.content.res.ColorStateList.valueOf(0x447F99BA),ui.shape(primary?ui.ACCENT:ui.palette.field,15),null));
  b.setStateListAnimator(null);b.setOnClickListener(v->action.run());
  LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-2,ui.dp(44));lp.setMargins(ui.dp(3),ui.dp(5),ui.dp(3),ui.dp(5));row.addView(b,lp);
 }
 protected void onCreate(Bundle state){
  BridgeStyle.applyTheme(this);super.onCreate(state);
  getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE|WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON);
  ui=new BridgeStyle(this);root=ui.screen();side=ui.column();LinearLayout head=new LinearLayout(this);
  head.setGravity(Gravity.CENTER_VERTICAL);
  status=new TextView(this);status.setTextColor(ui.INK);status.setTextSize(15);status.setPadding(ui.dp(14),0,0,0);
  head.addView(status,new LinearLayout.LayoutParams(0,-2,1));
  button(head,"×",this::finish);
  head.getChildAt(1).setContentDescription(t("Закрыть","Close"));
  head.setBackgroundColor(ui.PAPER);side.setBackgroundColor(ui.PAPER);
  status.setTypeface(Typeface.create("sans-serif-medium",Typeface.NORMAL));
  surface=new Surface();
  addPad();
  HorizontalScrollView bar=new HorizontalScrollView(this);
  LinearLayout row=new LinearLayout(this);bar.addView(row);bar.setHorizontalScrollBarEnabled(false);bar.setBackgroundColor(ui.PAPER);row.setPadding(ui.dp(4),0,ui.dp(4),0);
  header=head;toolbar=bar;systemFlags=getWindow().getDecorView().getSystemUiVisibility();
  button(row,t("Тачпад","Pad"),this::togglePad);
  padButton=row.getChildAt(0);
  button(row,"•••",()->{
   String[] names={t("Выделить мышью","Drag to select"),t("Ввести текст","Type"),t("На весь экран","Full screen"),t("Масштаб 100%","Reset zoom"),t("Качество","Quality"),t("Жесты","Gestures"),t("Переподключить","Reconnect"),t("Диагностика","Diagnostics")};
   int[] actions={15,6,4,5,9,10,13,14};
   new AlertDialog.Builder(this).setTitle(t("Экран ПК","PC screen")).setItems(names,(d,i)->row.getChildAt(actions[i]).performClick()).show();
  });
  row.getChildAt(1).setContentDescription(t("Управление","Controls"));
  button(row,"−",()->surface.adjust(.75f));button(row,"+",()->surface.adjust(1.4f));
  button(row,"⛶",()->fullscreen(true));button(row,"1×",()->surface.reset());
  button(row,t("Текст","Type"),this::type);
  button(row,"↵",()->send("enter","",0,0));button(row,"⌫",()->send("erase","",0,0));
  button(row,t("Качество","Quality"),()->new AlertDialog.Builder(this).setTitle(t("Длинная сторона кадра","Frame size")).setItems(new String[]{"960 px","1200 px","1440 px"},(d,i)->{if(link!=null){link.quality=960+240*i;link.wake.release();}}).show());
  button(row,t("Жесты","Gestures"),()->new AlertDialog.Builder(this).setTitle(t("Управление","Controls"))
    .setMessage(t("На тачпаде одно касание — ЛКМ, два подряд — двойной щелчок. Для выделения наведите указатель на свободное место, коснитесь дважды и ведите палец после второго касания. Можно также выбрать «Выделить мышью» и провести одним пальцем. Коснитесь двумя пальцами для ПКМ. Ведите двумя пальцами для прокрутки, разведите их для увеличения. Панель кнопок листается вбок. Увеличенное изображение можно перемещать одним пальцем. Для ввода сначала выберите поле на ПК. Не вводите пароли.","Tap to click, tap twice to double-click. Keep the second tap down and drag to select. Two fingers to right-click or scroll. Swipe the toolbar for more controls. Swipe to scroll. Pinch to zoom and drag to pan. Tap an editable field before typing. Never enter passwords.")).setPositiveButton("OK",null).show());
  button(row,"↑",()->pointer("wheelUp",px,py));button(row,"↓",()->pointer("wheelDown",px,py));
  button(row,t("Переподключить","Reconnect"),this::connect);
  button(row,t("Диагностика","Diagnostics"),()->new AlertDialog.Builder(this).setTitle(t("Сбои Nexora по данным Android","Nexora process exits")).setMessage(ScreenExit.summary(this,Lang.english())).setPositiveButton("OK",null).show());
  button(row,t("Выделить","Select"),()->{
   if(surface.frame==null)return;
   if(!landscape&&!portraitPad)togglePad();
   gestures.arm();touch.setText(t("Ведите пальцем","Drag now"));
  });
  root.addOnLayoutChangeListener((v,l,top,r,b,ol,ot,or,ob)->fit());
  layoutPanels();
 }
 void type(){
  if(surface.frame==null)return;
  EditText e=new EditText(this);e.setSingleLine(true);e.setFilters(new InputFilter[]{new InputFilter.LengthFilter(1024)});
  e.setHint(t("Без паролей","No passwords"));
  AlertDialog d=new AlertDialog.Builder(this).setTitle(t("Ввести на ПК","Type on PC")).setView(e)
    .setNegativeButton(android.R.string.cancel,null).setPositiveButton(t("Ввести","Type"),(dlg,w)->{String s=e.getText().toString();if(!s.isEmpty())send("type",s,0,0);}).create();
  d.getWindow().addFlags(WindowManager.LayoutParams.FLAG_SECURE);d.show();
 }
 void send(String op,String text,int x,int y){
  if(link==null||surface.frame==null)return;
  try{link.request(RemoteLink.op(op).put("Text",text).put("X",x).put("Y",y).put("Rev",1));}catch(JSONException ignored){}
 }
 void connect(){
  if(link!=null)link.stop();
  gestures.cancel();surface.show(null);status.setText(t("Подключение…","Connecting…"));link=new RemoteLink(this);link.start();
 }
 protected void onResume(){super.onResume();connect();}
 protected void onPause(){if(link!=null)link.stop();link=null;touch.removeCallbacks(singleTap);gestures.cancel();surface.show(null);super.onPause();}
 void receiveFrame(Bitmap b){boolean first=surface.frame==null;surface.show(b);fit();if(first){status.setTextColor(ui.palette.success);status.setText(t("●  Экран ПК","●  PC screen"));};}
 void warn(String reason){Toast.makeText(this,t("Действие недоступно","Action unavailable"),Toast.LENGTH_SHORT).show();}
 void offline(String why,boolean unused){status.setTextColor(ui.MUTED);if(full&&!"paused".equals(why))fullscreen(false);
  touch.removeCallbacks(singleTap);gestures.cancel();if("paused".equals(why)){surface.frame=null;surface.invalidate();}else surface.show(null);
  switch(why){
   case "memory":status.setText(t("Недостаточно памяти. Переподключитесь","Low memory. Reconnect"));break;
   case "paused":status.setText(t("Показ приостановлен","Sharing paused"));break;
   case "retry":status.setText(t("Переподключение…","Reconnecting…"));break;
   case "version":status.setText(t("Обновите Nexora на ПК","Update Nexora on PC"));break;
   case "denied":status.setText(t("Разрешите «Экран ПК» в Nexora на ПК","Allow PC screen on your PC"));break;
   case "automatic":status.setText(t("Включите автоподключение","Enable automatic connection"));break;
   default:status.setText(t("Проверьте сеть и доступ на ПК","Check network and PC permission"));
  }
 }
 final class Surface extends View {
  final Paint marker=new Paint(Paint.ANTI_ALIAS_FLAG);
  Bitmap frame;float zoom=1,dx,dy,scroll;
  boolean multi;
  RectF area=new RectF();Paint paint=new Paint(Paint.FILTER_BITMAP_FLAG);
  ScaleGestureDetector scale;GestureDetector tap;
  Surface(){
   super(RemoteApps.this);setBackgroundColor(Color.BLACK);
   scale=new ScaleGestureDetector(getContext(),new ScaleGestureDetector.SimpleOnScaleGestureListener(){
    public boolean onScale(ScaleGestureDetector d){
     float next=Math.min(6,Math.max(1,zoom*d.getScaleFactor())),k=next/zoom;
     dx=dx*k+(d.getFocusX()-getWidth()/2f)*(1-k);dy=dy*k+(d.getFocusY()-getHeight()/2f)*(1-k);zoom=next;touch.invalidate();invalidate();return true;
    }
   });scale.setQuickScaleEnabled(false);
   tap=new GestureDetector(getContext(),new GestureDetector.SimpleOnGestureListener(){
    public boolean onDown(MotionEvent e){scroll=0;return true;}
    public boolean onSingleTapUp(MotionEvent e){point("click",e);return true;}
    public void onLongPress(MotionEvent e){point("right",e);}
    public boolean onScroll(MotionEvent a,MotionEvent b,float x,float y){
     if(multi)return true;
     if(zoom>1){dx-=x;dy-=y;invalidate();}
     else if(Math.abs(scroll+=y)>ui.dp(36)){if(a!=null)point(scroll>0?"wheelDown":"wheelUp",a);scroll=0;}
     return true;
    }
   });
  }
  void point(String op,MotionEvent e){
   if(multi||!area.contains(e.getX(),e.getY()))return;
   pointer(op,(int)((e.getX()-area.left)*10000/area.width()),(int)((e.getY()-area.top)*10000/area.height()));
  }
  public boolean onTouchEvent(MotionEvent e){
   if(e.getActionMasked()==MotionEvent.ACTION_DOWN)multi=false;
   if(e.getPointerCount()>1)multi=true;
   scale.onTouchEvent(e);tap.onTouchEvent(e);return true;
  }
  void adjust(float factor){
   float next=Math.max(1,Math.min(6,zoom*factor)),k=next/zoom;
   if(!area.isEmpty()){
    dx=dx*k+(area.left+px*area.width()/10000-getWidth()/2f)*(1-k);
    dy=dy*k+(area.top+py*area.height()/10000-getHeight()/2f)*(1-k);
   }
   zoom=next;touch.invalidate();if(zoom==1)reset();else invalidate();
  }
  void reset(){zoom=1;touch.invalidate();dx=dy=0;invalidate();}
  void show(Bitmap value){frame=value;if(value==null){area.setEmpty();reset();}invalidate();}
  protected void onDraw(Canvas canvas){
   if(frame==null)return;
   float x=getWidth()/2f,y=getHeight()/2f,s=zoom*Math.min(x/frame.getWidth(),y/frame.getHeight());
   float w=frame.getWidth()*s,h=frame.getHeight()*s,mx=Math.max(0,w-x),my=Math.max(0,h-y);
   dx=Math.max(-mx,Math.min(mx,dx));dy=Math.max(-my,Math.min(my,dy));
   area.set(x+dx-w,y+dy-h,x+dx+w,y+dy+h);canvas.drawBitmap(frame,null,area,paint);
   float cx=area.left+px*area.width()/10000,cy=area.top+py*area.height()/10000;
   if(gestures.mode==PadMotion.DRAG){marker.setColor(0x664DDDB6);canvas.drawCircle(cx,cy,ui.dp(13),marker);}
   marker.setColor(Color.BLACK);canvas.drawCircle(cx,cy,ui.dp(6),marker);
   marker.setColor(0xFF8BF5D2);canvas.drawCircle(cx,cy,ui.dp(4),marker);
  }
 }
}
