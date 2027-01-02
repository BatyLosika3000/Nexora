package local.phonebridge;

// Coordinates are dp. Once a two-finger gesture starts it owns the whole contact.
final class PadMotion {
 interface Sink {void act(String op,float x,float y);}
 final Sink sink;
 PadMotion(Sink s){sink=s;}
 static int sideWidth(int w,int h,float ratio,int min,int max){
  return Math.min(w/3,Math.max(min,Math.min(max,w-Math.round(h*ratio))));
 }
 int mode;
 float sx,sy,x,y,span,scroll;
 long start,lastTap=-1000;float lastX,lastY;
 static final int DRAG=7,TAP_WINDOW=280;
 boolean moved,armed;
 void flush(){
  if(lastTap>=0){lastTap=-1000;sink.act("click",0,0);}
 }
 void arm(){
  cancel();armed=true;
 }

 void down(float a,float b,long now){
  boolean second=lastTap>=0&&now-lastTap<=TAP_WINDOW&&now>=lastTap&&Math.hypot(a-lastX,b-lastY)<50;
  if(!second)flush();
  moved=armed;second|=armed;armed=false;
  lastTap=-1000;mode=second?DRAG:1;sx=x=a;sy=y=b;start=now;scroll=0;
  if(second)sink.act("down",0,0);
 }
 void pair(float a,float b,float distance){
  if(mode!=1){cancel();return;}
  mode=2;sx=x=a;sy=y=b;span=Math.max(1,distance);
 }
 void move(float a,float b,float distance){
  if(mode==0||mode==6)return;
  float dx=a-x,dy=b-y;
  if(mode==1){
   if(Math.hypot(a-sx,b-sy)<5)return;
   mode=3;
  }
  if(mode==2){
   if(Math.abs(distance-span)>10&&Math.abs(distance-span)>Math.abs(b-sy)*1.3f)mode=5;
   else if(Math.abs(b-sy)>=7)mode=4;
   else if(Math.abs(a-sx)>10){cancel();return;}
   else return;
  }
  if(mode==DRAG){
   if(!moved&&Math.hypot(a-sx,b-sy)<2.5)return;
   moved=true;sink.act("drag",dx,dy);
  }
  if(mode==3)sink.act("move",dx,dy);
  if(mode==4){
   scroll+=dy;
   for(int n=0;n<3&&Math.abs(scroll)>=20;n++){
    sink.act(scroll<0?"wheelDown":"wheelUp",0,0);
    scroll+=scroll<0?20:-20;
   }
  }
  if(mode==5&&distance>1){
   sink.act("zoom",distance/span,0);span=distance;
  }
  x=a;y=b;
 }
 void liftPair(long now){
  mode=mode==2&&now-start<360?6:0;
 }
 void up(float a,float b,long now){
  if(mode==DRAG){
   if(Math.hypot(a-x,b-y)>0.1)move(a,b,0);
   boolean twice=!moved&&now-start<300;
   cancel();if(twice)sink.act("click",0,0);return;
  }
  if(mode==1&&Math.hypot(a-sx,b-sy)<6&&now-start<460){
   mode=0;lastTap=now;lastX=a;lastY=b;sink.act("pending",0,0);return;
  }
  if(mode==1&&now-start>=460)sink.act("right",0,0);
  if(mode==6&&now-start<450)sink.act("right",0,0);
  cancel();
 }
 void cancel(){armed=false;boolean release=mode==DRAG;mode=0;lastTap=-1000;if(release)sink.act("up",0,0);}
}
