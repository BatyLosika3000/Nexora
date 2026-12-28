package local.phonebridge;

import android.app.Activity;
import android.content.Context;
import android.content.res.ColorStateList;
import android.graphics.*;
import android.graphics.drawable.*;
import android.view.*;
import android.widget.*;

final class BridgeStyle {
 static final String THEME_KEY="appearance_theme";
 final Activity a;
 final Palette palette;
 final int PAPER,BASE,INK,MUTED,ACCENT,SOFT;
 static Palette palette(Context c){return new Palette(c.getSharedPreferences("pb",0).getString(THEME_KEY,"Smoke"));}
 static void applyTheme(Activity a){
  String name=palette(a).light?"NexoraLight":"NexoraDark";
  int id=a.getResources().getIdentifier(name,"style",a.getPackageName());
  if(id!=0)a.setTheme(id);
 }
 BridgeStyle(Activity a){this.a=a;palette=palette(a);PAPER=palette.surface;BASE=palette.base;INK=palette.ink;MUTED=palette.muted;ACCENT=palette.accent;SOFT=palette.selected;}
 int dp(float x){return Math.round(x*a.getResources().getDisplayMetrics().density);}
 GradientDrawable shape(int color,int r){GradientDrawable d=new GradientDrawable();d.setColor(color);d.setCornerRadius(dp(r));return d;}
 GradientDrawable material(int top,int bottom,int r,boolean line){
  GradientDrawable d=new GradientDrawable(GradientDrawable.Orientation.TL_BR,new int[]{top,bottom});
  d.setCornerRadius(dp(r));if(line)d.setStroke(Math.max(1,dp(.65f)),palette.outline);return d;
 }
 LinearLayout column(){LinearLayout l=new LinearLayout(a);l.setOrientation(LinearLayout.VERTICAL);return l;}
 LinearLayout screen(){
  LinearLayout root=column();root.setBackgroundColor(BASE);
  a.getWindow().setStatusBarColor(BASE);a.getWindow().setNavigationBarColor(BASE);
  a.getWindow().getDecorView().setSystemUiVisibility(palette.light?View.SYSTEM_UI_FLAG_LIGHT_STATUS_BAR|View.SYSTEM_UI_FLAG_LIGHT_NAVIGATION_BAR:0);
  root.setFitsSystemWindows(true);a.setContentView(root);return root;
 }
 LinearLayout card(LinearLayout parent){
  LinearLayout l=column();l.setBackground(material(palette.raised,PAPER,24,true));l.setPadding(dp(18),dp(15),dp(18),dp(16));
  LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.bottomMargin=dp(12);parent.addView(l,lp);return l;
 }
 TextView text(LinearLayout parent,String t,int sp,int color){
  TextView v=new TextView(a);v.setText(t);v.setTextSize(sp);v.setTextColor(color);v.setLineSpacing(dp(2),1);
  if(sp>=18)v.setTypeface(Typeface.create("sans-serif-medium",0));
  v.setPadding(0,dp(4),0,dp(5));parent.addView(v,new LinearLayout.LayoutParams(-1,-2));return v;
 }
 void style(Button b,int bg,int fg){
  b.setBackgroundTintList(null);b.setAllCaps(false);b.setTextSize(15);
  b.setTextColor(new ColorStateList(new int[][]{{-android.R.attr.state_enabled},{}},new int[]{MUTED,fg}));
  b.setTypeface(Typeface.create("sans-serif-medium",0));b.setMinWidth(0);b.setMinimumWidth(0);
  b.setStateListAnimator(null);b.setElevation(0);b.setMinHeight(dp(48));b.setMinimumHeight(dp(48));
  b.setPadding(dp(12),dp(9),dp(12),dp(9));
  StateListDrawable body=new StateListDrawable();
  body.addState(new int[]{-android.R.attr.state_enabled},shape(palette.field,18));
  body.addState(new int[]{},shape(bg,18));
  b.setBackground(new RippleDrawable(ColorStateList.valueOf(0x23000000|(INK&0xffffff)),body,shape(0xffffffff,18)));
 }
 Button action(LinearLayout parent,String t,boolean primary,View.OnClickListener hit){
  Button b=new Button(a);style(b,primary?ACCENT:SOFT,primary?palette.onAccent:INK);b.setText(t);b.setOnClickListener(hit);
  LinearLayout.LayoutParams lp=new LinearLayout.LayoutParams(-1,-2);lp.topMargin=dp(9);parent.addView(b,lp);return b;
 }
 void toggle(CheckBox c){
  c.setTextColor(new ColorStateList(new int[][]{{-android.R.attr.state_enabled},{}},new int[]{MUTED,INK}));
  c.setButtonTintList(new ColorStateList(new int[][]{{-android.R.attr.state_enabled},{android.R.attr.state_checked},{}},new int[]{palette.outline,ACCENT,MUTED}));
  c.setTextSize(15);c.setPadding(dp(9),dp(8),0,dp(8));c.setMinHeight(dp(48));
 }
 void brand(LinearLayout parent,String title){
  LinearLayout row=new LinearLayout(a);row.setGravity(Gravity.CENTER_VERTICAL);row.setPadding(dp(20),dp(14),dp(18),dp(12));
  ImageView logo=new ImageView(a);
  logo.setImageDrawable(a.getApplicationInfo().loadIcon(a.getPackageManager()));
  logo.setScaleType(ImageView.ScaleType.FIT_CENTER);
  row.addView(logo,dp(38),dp(38));TextView h=text(row,title,25,INK);h.setPadding(dp(11),0,0,0);parent.addView(row);
 }
 void nav(Button b,int index,boolean selected){
  style(b,selected?SOFT:BASE,selected?INK:MUTED);
  b.setPadding(dp(2),dp(7),dp(2),dp(7));b.setTextSize(12);b.setSingleLine(true);b.setGravity(Gravity.CENTER);
  b.setMinHeight(dp(64));b.setMinimumHeight(dp(64));b.setCompoundDrawablePadding(dp(4));
  Drawable icon=new NavGlyph(index,selected?ACCENT:MUTED);icon.setBounds(0,0,dp(22),dp(22));
  b.setCompoundDrawables(null,icon,null,null);b.setSelected(selected);
 }
 private final class NavGlyph extends Drawable {
  final int kind; final Paint p=new Paint(Paint.ANTI_ALIAS_FLAG);
  NavGlyph(int k,int color){kind=k;p.setColor(color);p.setStyle(Paint.Style.STROKE);p.setStrokeWidth(1.7f);p.setStrokeCap(Paint.Cap.ROUND);p.setStrokeJoin(Paint.Join.ROUND);}
  public void draw(Canvas c){c.save();c.translate(getBounds().left,getBounds().top);c.scale(getBounds().width()/24f,getBounds().height()/24f);
   if(kind==0){c.drawRoundRect(3,4,21,17,2,2,p);c.drawLine(12,17,12,21,p);c.drawLine(7,21,17,21,p);}
   else if(kind==1){Path path=new Path();path.moveTo(4,17);path.lineTo(6,14);path.lineTo(6,9);path.cubicTo(6,2,18,2,18,9);path.lineTo(18,14);path.lineTo(20,17);path.close();c.drawPath(path,p);c.drawArc(9,17,15,22,0,180,false,p);}
   else {Path path=new Path();for(int i=0;i<32;i++){double ang=i*Math.PI/16;float r=(i%4==0||i%4==3)?9.4f:7.7f;float x=12+r*(float)Math.cos(ang),y=12+r*(float)Math.sin(ang);if(i==0)path.moveTo(x,y);else path.lineTo(x,y);}path.close();c.drawPath(path,p);c.drawCircle(12,12,3.2f,p);}
   c.restore();}
  public void setAlpha(int a){p.setAlpha(a);}
  public void setColorFilter(ColorFilter f){p.setColorFilter(f);}
  public int getOpacity(){return PixelFormat.TRANSLUCENT;}
 }
}
