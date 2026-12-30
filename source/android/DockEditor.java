package local.phonebridge;

import android.app.*;
import android.content.res.ColorStateList;
import android.graphics.*;
import android.os.*;
import android.provider.Settings;
import android.view.*;
import android.widget.*;
import java.util.Locale;
import java.util.function.Consumer;
import static local.phonebridge.DockStyle.tr;

public final class DockEditor extends Activity {
 BridgeStyle ui;
 DockStyle style;
 Preview preview;
 LinearLayout column,card,nav;
 ScrollView scroll;
 int page,mode;

 static Button chip(BridgeStyle u,String name,boolean active){
  Button b=new Button(u.a);
  u.style(b,active?u.ACCENT:u.palette.field,active?u.palette.onAccent:u.INK);
  b.setText(name);b.setSelected(active);b.setTextSize(13);b.setPadding(u.dp(4),u.dp(6),u.dp(4),u.dp(6));return b;
 }
 static LinearLayout.LayoutParams cell(BridgeStyle u){
  LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(0,-2,1);
  int d=u.dp(2);lp.setMargins(d,d,d,d);return lp;
 }
 static void themes(BridgeStyle u,LinearLayout box,String chosen,Consumer<String> on){
  HorizontalScrollView list=new HorizontalScrollView(u.a);list.setHorizontalScrollBarEnabled(false);
  LinearLayout row=new LinearLayout(u.a);list.addView(row);box.addView(list,new LinearLayout.LayoutParams(-1,-2));
  for(String name:Palette.NAMES){
   Palette pal=new Palette(name);
   Button b=chip(u,name.equals(chosen)?"✓ "+name:name,false);
   b.setBackground(u.material(Palette.mix(pal.surface,pal.accent,.35),pal.surface,16,true));b.setTextColor(pal.ink);
   LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(u.dp(104),u.dp(68));lp.setMargins(0,u.dp(6),u.dp(6),u.dp(6));row.addView(b,lp);
   b.setOnClickListener(v->on.accept(name));
   if(name.equals(chosen))list.post(()->list.scrollTo(Math.max(0,b.getLeft()-u.dp(32)),0));
  }
 }
 protected void onCreate(Bundle b){
  BridgeStyle.applyTheme(this);super.onCreate(b);ui=new BridgeStyle(this);
  style=b==null?DockStyle.load():new DockStyle(b.getString("draft","{}"));
  if(b!=null){mode=Math.min(3,b.getInt("mode"));page=b.getInt("page");}
  Window window=getWindow();
  if(Build.VERSION.SDK_INT>=30)window.setDecorFitsSystemWindows(false);
  WindowManager.LayoutParams lp=window.getAttributes();
  lp.layoutInDisplayCutoutMode=Build.VERSION.SDK_INT>=30?3:1;window.setAttributes(lp);
  window.setStatusBarColor(Color.TRANSPARENT);window.setNavigationBarColor(ui.BASE);
  window.getDecorView().setSystemUiVisibility(View.SYSTEM_UI_FLAG_LAYOUT_FULLSCREEN|View.SYSTEM_UI_FLAG_LAYOUT_STABLE|(ui.palette.light?View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR|View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR:0));
  LinearLayout root=ui.column();root.setBackgroundColor(ui.BASE);
  root.setOnApplyWindowInsetsListener((v,in)->{v.setPadding(in.getSystemWindowInsetLeft(),0,in.getSystemWindowInsetRight(),in.getSystemWindowInsetBottom());return in;});
  setContentView(root);
  preview=new Preview();root.addView(preview,new LinearLayout.LayoutParams(-1,Math.min(ui.dp(222),getResources().getDisplayMetrics().heightPixels/3)));
  nav=new LinearLayout(this);root.addView(nav);
  scroll=new ScrollView(this);scroll.setVerticalScrollBarEnabled(false);scroll.setOverScrollMode(View.OVER_SCROLL_IF_CONTENT_SCROLLS);root.addView(scroll,new LinearLayout.LayoutParams(-1,0,1));
  column=ui.column();column.setPadding(ui.dp(12),ui.dp(10),ui.dp(12),0);scroll.addView(column);
  LinearLayout bottom=new LinearLayout(this);root.addView(bottom);
  Button back=chip(ui,tr("Отмена","Cancel"),false),reset=chip(ui,tr("Сбросить","Reset"),false),save=chip(ui,tr("Сохранить","Save"),true);
  bottom.addView(back,cell(ui));bottom.addView(reset,cell(ui));bottom.addView(save,cell(ui));
  back.setOnClickListener(v->finish());
  reset.setOnClickListener(v->{style=new DockStyle("{}");render(false);});
  save.setOnClickListener(v->{style.save();finish();});
  render(false);
 }
 protected void onResume(){super.onResume();DockOverlay.editing=true;DockOverlay.close();CameraDrop.reload(this);preview.invalidate();}
 protected void onPause(){DockOverlay.editing=false;CameraDrop.reload(getApplicationContext());super.onPause();}
 protected void onSaveInstanceState(Bundle b){super.onSaveInstanceState(b);b.putString("draft",style.values.toString());b.putInt("mode",mode);b.putInt("page",page);}
 void section(String title){card=ui.card(column);ui.text(card,title,18,ui.INK);}
 void toggle(String title,String key,boolean def){
  CheckBox b=new CheckBox(this);ui.toggle(b);b.setText(title);b.setChecked(style.on(key,def));card.addView(b);
  b.setOnCheckedChangeListener((v,on)->{style.set(key,on);preview.invalidate();});
 }
 void range(String title,String key,int min,int max,int def,String unit){
  TextView label=ui.text(card,"",14,ui.MUTED);
  SeekBar bar=new SeekBar(this);bar.setMin(min);bar.setMax(max);bar.setProgress(style.n(key,def));
  bar.setProgressTintList(ColorStateList.valueOf(ui.ACCENT));bar.setThumbTintList(ColorStateList.valueOf(ui.ACCENT));bar.setContentDescription(title);
  card.addView(bar,new LinearLayout.LayoutParams(-1,ui.dp(38)));
  bar.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener(){
   public void onStartTrackingTouch(SeekBar s){}
   public void onStopTrackingTouch(SeekBar s){}
   public void onProgressChanged(SeekBar s,int n,boolean user){if(user){style.set(key,n);preview.invalidate();}label.setText(title+"    "+format(key,n)+unit);}
  });
  label.setText(title+"    "+format(key,bar.getProgress())+unit);
 }
 String format(String key,int n){return key.equals("stroke")?String.format(Locale.ROOT,"%.1f",n/10f):Integer.toString(n);}
 void color(String title,String key,int def){
  int value=style.n(key,def);
  Button button=ui.action(card,title+"   "+String.format(Locale.ROOT,"#%06X",value&0xffffff),false,v->{
   if(key.equals("success"))preview.state=1;
   else if(key.equals("failure"))preview.state=2;
   else preview.state=0;
   LinearLayout picker=ui.column();picker.setPadding(ui.dp(22),ui.dp(8),ui.dp(22),ui.dp(4));
   TextView hex=ui.text(picker,"",17,ui.INK);int[] channels={value>>16&255,value>>8&255,value&255};
   boolean had=style.values.has(key);
   Runnable change=()->{
    int rgb=Color.rgb(channels[0],channels[1],channels[2]);hex.setText(String.format(Locale.ROOT,"#%06X",rgb&0xffffff));
    hex.setBackground(ui.shape(rgb,10));hex.setTextColor(Palette.luminance(rgb)>.18?Color.BLACK:Color.WHITE);hex.setGravity(Gravity.CENTER);
    style.set(key,rgb);preview.invalidate();
   };
   for(int j=0;j<3;j++){
    final int i=j;SeekBar bar=new SeekBar(this);bar.setMax(255);bar.setProgress(channels[i]);bar.setContentDescription(new String[]{"R","G","B"}[i]);
    bar.setProgressTintList(ColorStateList.valueOf(new int[]{0xffef6372,0xff38ae89,0xff6faaff}[i]));
    bar.setOnSeekBarChangeListener(new SeekBar.OnSeekBarChangeListener(){
     public void onStartTrackingTouch(SeekBar s){}
     public void onStopTrackingTouch(SeekBar s){}
     public void onProgressChanged(SeekBar s,int n,boolean user){channels[i]=n;change.run();}
    });picker.addView(bar,new LinearLayout.LayoutParams(-1,ui.dp(52)));
   }
   change.run();Runnable undo=()->{if(had)style.set(key,value);else style.values.remove(key);preview.invalidate();};
   AlertDialog d=new AlertDialog.Builder(this).setTitle(title).setView(picker).setNegativeButton(Lang.t("Отмена"),(dialog,k)->undo.run()).setPositiveButton("OK",(dialog,k)->render(true)).setNeutralButton(Lang.t("Сбросить"),(dialog,k)->{style.values.remove(key);render(true);}).create();
   d.setOnCancelListener(dialog->undo.run());d.show();d.getWindow().setGravity(Gravity.BOTTOM);d.getWindow().setDimAmount(.08f);
  });

  android.graphics.drawable.GradientDrawable dot=ui.shape(Palette.opaque(value),12);dot.setSize(ui.dp(18),ui.dp(18));dot.setStroke(1,ui.palette.outline);button.setCompoundDrawablesWithIntrinsicBounds(dot,null,null,null);
 }
 void options(String[] items,int selected,int cols,Consumer<Integer> pick){
  LinearLayout row=null;
  for(int j=0;j<items.length;j++){
   if(j%cols==0){row=new LinearLayout(this);card.addView(row);}
   final int i=j;Button b=chip(ui,items[i],i==selected);row.addView(b,cell(ui));b.setOnClickListener(v->pick.accept(i));
  }
 }
 void render(boolean keep){
  int pos=keep?scroll.getScrollY():0;
  nav.removeAllViews();column.removeAllViews();
  String[] tabs={tr("Камера","Camera"),tr("Карточки","Cards"),tr("Эффекты","Effects")};
  for(int j=0;j<tabs.length;j++){final int i=j;Button b=chip(ui,tabs[i],page==i);nav.addView(b,cell(ui));b.setOnClickListener(v->{page=i;if(i!=0&&mode==0)mode=1;render(false);});}
  if(page==0){
   section(tr("Индикатор камеры","Camera indicator"));
   toggle(tr("Показывать док","Show dock"),"enabled",true);
   toggle(tr("Индикатор в режиме ожидания","Show indicator when idle"),"idle",false);
   if(!Settings.canDrawOverlays(this))ui.action(card,tr("Разрешить поверх окон","Allow overlays"),false,v->CameraDrop.preview(this));
   options(Lang.english()?DockStyle.enShapes:DockStyle.shapes,style.shape(),3,i->{style.set("shape",i);render(true);});
   section(tr("Привязка к вырезу","Camera alignment"));
   range(tr("Размер индикатора","Indicator size"),"size0",50,140,100,"%");
   ui.action(card,tr("По центру выреза","Align to cutout"),false,v->{style.set("x",0);style.set("y",0);style.set("radius",0);render(true);});
   range(tr("По горизонтали","Horizontal"),"x",-200,200,0," dp");
   range(tr("По вертикали","Vertical"),"y",-24,88,0," dp");
   range(tr("Радиус · поправка","Radius adjustment"),"radius",-10,24,0," dp");
   range(tr("Толщина","Stroke"),"stroke",8,80,26," dp");
   range(tr("Длина полоски","Line length"),"length",16,192,78," dp");
   range(tr("Начальный угол","Start angle"),"angle",0,360,style.shape()==2?150:270,"°");
   range(tr("Размах дуги","Arc span"),"sweep",30,350,240,"°");
   range(tr("Число сегментов","Segment count"),"segments",3,32,12,"");
   toggle(tr("Против часовой стрелки","Reverse direction"),"reverse",false);
   toggle(tr("Значок транспорта","Connection icon"),"transport",true);
   section(tr("Свет и цвет","Light and colour"));
   options(new String[]{tr("Процесс","Progress"),tr("Готово","Done"),tr("Ошибка","Error")},preview.state,3,i->{preview.state=i;render(true);});
   range(tr("Яркость линии","Line opacity"),"ringAlpha",10,100,100,"%");
   range(tr("Фоновая дорожка","Track opacity"),"track",0,100,52,"%");
   range(tr("Свечение","Glow"),"glow",0,12,3," dp");
   color(tr("Начало градиента","Gradient start"),"accent",style.palette().accent);
   color(tr("Конец градиента","Gradient end"),"end",Palette.mix(style.accent(),style.palette().ink,.38));
   color(tr("Готово","Complete"),"success",style.palette().success);
   color(tr("Ошибка","Error"),"failure",style.palette().error);
   range(tr("Пример прогресса","Sample progress"),"sample",1,100,72,"%");
  }else{
   section(tr("Предпросмотр","Preview"));
   options(Lang.english()?DockStyle.enModes:DockStyle.modes,mode,2,i->{mode=i;render(true);});
   if(mode==1)ui.action(card,tr("Повторить анимацию","Replay animation"),false,v->preview.play());
   range(tr("Размер · ","Size · ")+(Lang.english()?DockStyle.enModes:DockStyle.modes)[mode],"size"+mode,50,140,100,"%");
   ui.action(card,tr("Применить размер ко всем","Apply size to all"),false,v->{int size=style.scale(mode);for(int i=0;i<4;i++)style.set("size"+i,size);render(true);});
   if(page==1){
    section(tr("Палитра дока","Dock theme"));
    themes(ui,card,style.palette().name,name->{style.set("theme",name);for(String key:new String[]{"accent","end","bg","ink","success","failure"})style.values.remove(key);render(true);});
    color(tr("Фон","Background"),"bg",style.palette().surface);color(tr("Текст","Text"),"ink",style.palette().ink);
    color(tr("Акцент","Accent"),"accent",style.palette().accent);
    range(tr("Отступ сверху","Top offset"),"offset",0,64,10," dp");
    range(tr("Время показа","Display time"),"seconds",2,20,6,tr(" с"," s"));
    toggle(tr("Скрывать имена файлов","Hide file names"),"private",false);
    toggle(tr("Карточка передачи","Transfer card"),"progress",style.shape()==6);
    ui.text(card,tr("Удерживай полученное уведомление для списка.","Hold a received alert to view the inbox."),13,ui.MUTED);
   }else{
    section(tr("Материал","Material"));
    options(new String[]{tr("Жидкое стекло","Liquid glass"),tr("Сатин","Satin"),tr("Неон","Neon"),tr("Без эффектов","Plain")},-1,2,i->{
     int[] v=new int[][]{{78,60,48,89,6},{24,24,65,98,1},{48,85,75,93,10},{0,0,0,100,0}}[i];
     int k=0;for(String key:new String[]{"glass","rim","shadow","opacity","glow"})style.set(key,v[k++]);render(true);
    });
    range(tr("Глубина стекла","Glass depth"),"glass",0,100,32,"%");range(tr("Обводка","Rim"),"rim",0,100,24,"%");
    range(tr("Тень","Shadow"),"shadow",0,100,45,"%");range(tr("Непрозрачность","Opacity"),"opacity",45,100,96,"%");
    range(tr("Скругления","Corners"),"corners",0,40,21," dp");
    toggle(tr("Анимации дока","Dock animations"),"motion",true);range(tr("Скорость","Speed"),"speed",50,200,100,"%");
   }
  }
  scroll.post(()->scroll.scrollTo(0,pos));preview.invalidate();
  if(!keep||mode!=preview.lastMode){preview.lastMode=mode;if(mode==1&&page!=0)preview.play();}
 }
 final class Preview extends View {
  final DockArt art=new DockArt();
  int state,lastMode;
  float fraction=1;
  android.animation.ValueAnimator anim;
  void play(){
   if(anim!=null)anim.cancel();
   fraction=1;
   if(!style.on("motion",true)||!android.animation.ValueAnimator.areAnimatorsEnabled()){invalidate();return;}
   anim=android.animation.ValueAnimator.ofFloat(0,1);
   anim.setInterpolator(new android.view.animation.LinearInterpolator());
   anim.setDuration(style.duration(CameraFlight.OPEN_MS));
   anim.addUpdateListener(v->{fraction=(float)v.getAnimatedValue();invalidate();});
   anim.start();
  }
  protected void onDetachedFromWindow(){if(anim!=null)anim.cancel();super.onDetachedFromWindow();}
  Preview(){super(DockEditor.this);setLayerType(LAYER_TYPE_SOFTWARE,null);setContentDescription(tr("Предпросмотр дока","Dock preview"));}
  protected void onDraw(Canvas c){
   float d=getResources().getDisplayMetrics().density,w=getWidth()/d,h=getHeight()/d;
   c.save();c.scale(d,d);
   Paint p=new Paint();p.setShader(new LinearGradient(0,0,w,h,ui.BASE,Palette.mix(ui.BASE,ui.ACCENT,.22),Shader.TileMode.CLAMP));c.drawRect(0,0,w,h,p);
   float x=w/2,y=15,r=11,status=28;
   WindowInsets wi=getRootWindowInsets();
   if(wi!=null){
    status=Math.max(status,wi.getStableInsetTop()/d);
    DisplayCutout cut=wi.getDisplayCutout();
    if(cut!=null){Rect b=cut.getBoundingRectTop();if(!b.isEmpty()&&b.width()<getWidth()/3){x=b.exactCenterX()/d;y=b.exactCenterY()/d;r=Math.max(10,Math.min(19,Math.max(b.width(),b.height())/(2*d)+2));}}
   }
   r=Math.max(6,r+style.n("radius",0))*style.scale(0)/100f;
   float margin=r+1+style.n("stroke",26)/20f;
   x=Math.max(margin,Math.min(w-margin,x+style.n("x",0)));y=Math.max(margin,y+style.n("y",0));
   float progress=style.n("sample",72)/100f;
   art.ring(c,style,x,y,r,state==0?progress:1,state==0?0:1,state==2);
   if(mode!=0&&page!=0){
    float scale=Math.min(style.scale(mode)/100f,w/DockArt.width(mode));
    float top=Math.max(status,y+r)+style.n("offset",10);
    if(top+scale*DockArt.height(mode)>h)top=Math.max(status,h-scale*DockArt.height(mode));
    c.translate((w-scale*DockArt.width(mode))/2,top);c.scale(scale,scale);
    String a=mode==1?tr("Файл получен","File received"):mode==3?tr("Передача файла","File transfer"):style.on("private",false)?"Nexora":"Photos.zip";
    if(mode==1)art.notice(c,style,a,style.on("private",false)?"Nexora":"Photos.zip",fraction,
      (x-(w-scale*DockArt.width(mode))/2)/scale,(y-top)/scale,r/scale);
    else art.card(c,style,mode,a,style.on("private",false)?"Nexora":"Notes.pdf",progress);
   }else{
    art.text(c,tr("Предпросмотр","Preview"),22,h-48,w-44,19,ui.INK,true);
    art.text(c,tr("Индикатор расположен у камеры","Indicator aligned with the camera"),22,h-24,w-44,14,ui.MUTED,false);
   }
   c.restore();
  }
 }
}
