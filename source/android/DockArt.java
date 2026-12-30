package local.phonebridge;

import android.graphics.*;
import android.text.TextPaint;
import android.text.TextUtils;

// All drawing uses dp in the local canvas, so the preview and real surfaces
// use identical geometry, including the fractional-width strokes.
final class DockArt {
 final TextPaint p=new TextPaint(Paint.ANTI_ALIAS_FLAG|Paint.SUBPIXEL_TEXT_FLAG);
 final RectF rect=new RectF();
 final CameraFlight flight=new CameraFlight();
 static int height(int mode){return mode==2?126:76;}
 static int width(int mode){return 316;}
 static int blendAlpha(int c,int a){return (c&0xffffff)|(Math.min(255,Math.max(0,a))<<24);}
 void ring(Canvas c,DockStyle s,float x,float y,float radius,float fill,float result,boolean failed){
  int type=s.shape();if(type==6)return;
  Palette pal=s.palette();
  float thick=s.n("stroke",26)/10f,half=s.barHalf(radius),a=s.n("ringAlpha",100)/100f;
  int color=s.accent(),end=Palette.opaque(s.n("end",Palette.mix(color,pal.ink,.38)));
  int success=Palette.opaque(s.n(failed?"failure":"success",failed?pal.error:pal.success));
  color=Palette.mix(color,success,result);end=Palette.mix(end,success,result);
  p.reset();p.setAntiAlias(true);p.setStrokeCap(Paint.Cap.ROUND);p.setStrokeWidth(thick);
  float sweep=type==2?s.n("sweep",240):360;
  float start=s.n("angle",type==2?150:270);
  rect.set(x-radius,y-radius,x+radius,y+radius);
  float lineY=y+radius+thick/2+2;
  for(int pass=0;pass<2;pass++){
   float t=pass==0?1:Math.max(.012f,Math.min(1,fill));
   boolean reverse=s.on("reverse",false);
   p.setStyle(Paint.Style.STROKE);
   if(pass==0){
    p.setColor(blendAlpha(pal.outline,Math.round(a*2.55f*s.n("track",52))));
   }else{
    p.setColor(color);
    p.setShader(new LinearGradient(x-half,y-radius,x+half,y+radius,color,end,Shader.TileMode.CLAMP));
    p.setAlpha(Math.round(a*255));
    int glow=s.n("glow",3);
    if(glow>0)p.setShadowLayer(glow,0,0,blendAlpha(color,172));
   }
   if(type==1){
    int sections=s.n("segments",12);float d=360f/sections;
    float gap=Math.min(d*.75f,thick*60/radius+4);
    for(int k=0;k<sections;k++){
     float part=Math.min(1,t*sections-k);
     if(part>0)c.drawArc(rect,start+(reverse?-1:1)*(k*d+gap*.5f),(reverse?-1:1)*part*(d-gap),false,p);
    }
   }else if(type==3||type==4){
    float left=reverse?x+half:x-half,right=left+(reverse?-1:1)*2*half*t;
    p.setStrokeWidth(type==4?thick+5:thick);
    c.drawLine(left,lineY,right,lineY,p);
   }else if(type==5){
    p.setStyle(Paint.Style.FILL);c.drawCircle(x+radius+half+4,y,half*(.5f+.5f*t),p);
   }else c.drawArc(rect,start,(reverse?-1:1)*sweep*t,false,p);
   p.setShader(null);p.clearShadowLayer();
  }
 }
 void text(Canvas c,String v,float x,float y,float max,float size,int ink,boolean bold){
  p.setStyle(Paint.Style.FILL);p.setColor(ink);p.setTextSize(size);p.setFakeBoldText(bold);
  String line=TextUtils.ellipsize(v.replace('\n',' '),p,Math.max(1,max),TextUtils.TruncateAt.END).toString();
  c.drawText(line,x,y,p);p.setFakeBoldText(false);
 }
 void bar(Canvas c,float x,float y,float w,float fraction,int base,int ink){
  c.drawColor(Color.TRANSPARENT);p.setColor(base);c.drawRoundRect(x,y,x+w,y+4,2,2,p);
  p.setColor(ink);c.drawRoundRect(x,y,x+w*Math.max(0,Math.min(1,fraction)),y+4,2,2,p);
 }
 void card(Canvas c,DockStyle s,int mode,String title,String second,float progress){
  paintCard(c,s,mode,title,second,progress,null);
 }
 void notice(Canvas c,DockStyle s,String title,String second,float t,float cx,float cy,float radius){
  if(t<=0)return;
  flight.sample(t,cx,cy,radius,s.n("corners",21));
  paintCard(c,s,1,title,second,1,flight);
 }
 private void paintCard(Canvas c,DockStyle s,int mode,String title,String second,float progress,CameraFlight f){
  Palette pal=s.palette();int bg=Palette.opaque(s.n("bg",pal.surface)),ink=Palette.opaque(s.n("ink",pal.ink)),accent=s.accent();
  int muted=Palette.mix(ink,bg,.22),w=width(mode),h=height(mode);
  float glass=s.n("glass",32)/100f,rad=Math.min((h-16)/2f,s.n("corners",21));
  int alpha=Math.round(2.55f*s.n("opacity",96));
  if(f==null)rect.set(8,6,w-8,h-10);
  else{
   rect.set(f.x-f.halfWidth,f.y-f.halfHeight,f.x+f.halfWidth,f.y+f.halfHeight);
   rad=f.corner;alpha=Math.round(alpha*f.alpha);
  }
  p.reset();p.setAntiAlias(true);p.setSubpixelText(true);
  if(s.n("shadow",45)>0)p.setShadowLayer(7,0,3,blendAlpha(0,Math.round(s.n("shadow",45)*1.9f*(f==null?1:f.alpha))));
  p.setShader(new LinearGradient(rect.left,rect.top,rect.right,rect.bottom,new int[]{blendAlpha(Palette.mix(bg,0xffffffff,glass*.24),alpha),blendAlpha(Palette.mix(bg,accent,glass*.09),alpha),blendAlpha(bg,alpha)},new float[]{0,.44f,1},Shader.TileMode.CLAMP));
  c.drawRoundRect(rect,rad,rad,p);p.clearShadowLayer();p.setShader(null);
  p.setStyle(Paint.Style.STROKE);p.setStrokeWidth(.8f);p.setColor(blendAlpha(pal.light?0x2d406b:0xffffff,Math.round(s.n("rim",24)*2*(f==null?1:f.alpha))));c.drawRoundRect(rect,rad,rad,p);
  p.setStyle(Paint.Style.FILL);
  if(f!=null){
   if(f.ink<=0)return;
   // Reveal the final-resolution text without stretching its baseline.
   c.save();c.clipRect(rect);c.translate(0,-6*(1-f.ink));
   c.saveLayerAlpha(0,0,w,h,Math.round(255*f.ink));
  }
  if(mode==2){
   text(c,DockStyle.tr("Полученные","Received"),24,30,w-52,14,accent,true);
   for(int i=0;i<2;i++){
    int y=40+i*36;p.setColor(blendAlpha(ink,18));c.drawRoundRect(20,y,w-20,y+31,10,10,p);
    text(c,i==0?title:second,32,y+21,w-64,13,ink,false);
   }
  }else if(mode==3){
   text(c,title,24,31,w-90,14,ink,true);text(c,Math.round(100*progress)+"%",w-64,31,50,13,accent,true);
   bar(c,24,47,w-48,progress,Palette.mix(bg,ink,.18),accent);
  }else{
   p.setColor(blendAlpha(accent,42));c.drawCircle(39,36,17,p);
   p.setColor(accent);c.drawRoundRect(30,31,48,42,2,2,p);c.drawRoundRect(30,28,39,34,2,2,p);
   text(c,title,66,32,w-100,14,ink,true);text(c,second,66,51,w-100,12,muted,false);
   text(c,"›",w-30,43,17,22,muted,false);
  }
  if(f!=null){c.restore();c.restore();}
 }
}
