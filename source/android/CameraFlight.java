package local.phonebridge;

// Coordinates are in the final card's logical units. Reversing time restores
// exactly the same path, even for an off-centre cutout or custom card scale.
final class CameraFlight {
 static final int OPEN_MS=560,CLOSE_MS=410;
 float x,y,halfWidth,halfHeight,corner,ink,alpha;
 // At rest and in flight the surface has one origin. Keep the seed inside
 // its top edge, including offset cutouts and scaled down notifications.
 static float originX(float x){return Math.max(19,Math.min(297,x));}
 static float originY(float y,float r){return Math.max(Math.min(19,Math.max(3,r*.76f)),Math.min(36,y));}
 static float ease(float n){
  float t=Math.max(0,Math.min(1,n));
  return t*t*(3-2*t);
 }
 static float mix(float from,float to,float q){return from+(to-from)*q;}
 void sample(float time,float cx,float cy,float radius,float rounding){
  float move=ease(time/.88f),grow=ease((time-.09f)/.91f);
  x=mix(cx,158,move);
  y=mix(cy,36,move);
  float seed=Math.min(19,Math.max(3,radius*.76f));
  halfWidth=mix(seed,150,grow);
  halfHeight=mix(seed,30,ease((time-.04f)/.88f));
  corner=mix(seed,Math.min(30,rounding),grow);
  ink=ease((time-.53f)/.44f);
  alpha=ease(time/.22f);
 }
}
