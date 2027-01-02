package local.phonebridge;

public final class CameraFlightTest {
 static void check(boolean ok){if(!ok)throw new AssertionError();}
 static boolean near(float a,float b){return Math.abs(a-b)<.001f;}
 public static void main(String[] args){
  CameraFlight f=new CameraFlight();
  for(float scale:new float[]{.5f,1f,1.4f})for(float x:new float[]{-80,158,425}){
   float cx=158+(x-158)/scale,cy=-27/scale,r=15/scale;
   float ox=CameraFlight.originX(cx),oy=CameraFlight.originY(cy,r);
   f.sample(0,ox,oy,r,23);
   check(f.x-f.halfWidth>=0&&f.x+f.halfWidth<=316&&f.y>=f.halfHeight);
   f.sample(.9999f,ox,oy,r,23);float x0=f.x,y0=f.y;
   f.sample(1,ox,oy,r,23);check(near(x0,f.x)&&near(y0,f.y));
   f.sample(0,cx,cy,r,23);
   check(near(f.x,cx)&&near(f.y,cy)&&f.ink==0&&f.alpha==0&&near(f.halfWidth,f.halfHeight));
   for(int i=1;i<=200;i++){
    float width=f.halfWidth,h=f.halfHeight,ink=f.ink,a=f.alpha,y=f.y,dx=Math.abs(158-f.x);
    f.sample(i/200f,cx,cy,r,23);
    check(f.halfWidth>=width&&f.halfHeight>=h&&f.y>=y&&Math.abs(158-f.x)<=dx+.001f);
    check(f.alpha>=a&&f.ink>=ink&&f.ink<=f.alpha&&f.alpha<=1);
    check(i>106||f.ink==0);
   }
   check(near(f.x,158)&&near(f.y,36)&&near(f.halfWidth,150)&&near(f.halfHeight,30));
   check(near(f.corner,23)&&near(f.alpha,1)&&near(f.ink,1));
  }
  System.out.println("Off-centre camera, 50-140% sizes, growth and text reveal OK");
 }
}
