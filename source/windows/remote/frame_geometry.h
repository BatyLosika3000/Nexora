#pragma once
#include <algorithm>
#include <cstdint>
#include <cstddef>
using std::size_t;
namespace nxframe {
struct Rect { int l,t,r,b; };
struct Crop { int x,y,w,h,ow,oh; };
inline bool safeSize(int w,int h) {return w>0&&h>0&&w<=8192&&h<=8192&&int64_t(w)*h<=16000000;}
inline bool crop(int w,int h,Rect client,Rect base,Crop& c) {
 // Only use coordinate spaces whose extents match. Never crop from another
 // window and never guess a desktop origin on multi-monitor or DPI changes.
 const int bw=base.r-base.l,bh=base.b-base.t,cw=client.r-client.l,ch=client.b-client.t;
 if (!safeSize(w,h)||bw!=w||bh!=h||!safeSize(cw,ch)||client.l<base.l||client.r>base.r||client.t<base.t||client.b>base.b) return false;
 c.x=client.l-base.l;c.y=client.t-base.t;c.w=cw;c.h=ch;
 double s=std::min({1.,900./cw,960./ch});
 c.ow=std::max(1,int(cw*s));c.oh=std::max(1,int(ch*s));return true;
}
inline bool resize(const uint8_t* src,size_t stride,const Crop& c,uint8_t* out,size_t cap){
 if (!src||!out||!safeSize(c.w,c.h)||c.ow<1||c.oh<1||c.ow>900||c.oh>960||c.ow>c.w||c.oh>c.h||stride<size_t(c.w)*4||cap<size_t(c.ow)*c.oh*4)return false;
 // Bilinear sampling from a pitched staging texture cropped to the client.
 for(int y=0;y<c.oh;++y){
  const unsigned sy=c.oh==1?0:unsigned(int64_t(y)*(c.h-1)*256/(c.oh-1)),iy=sy>>8,fy=sy&255u;
  const auto* a=src+size_t(iy)*stride;
  const auto* b=src+size_t(std::min<int>(iy+1,c.h-1))*stride;
  for(int x=0;x<c.ow;++x){
   const unsigned sx=c.ow==1?0:unsigned(int64_t(x)*(c.w-1)*256/(c.ow-1)),ix=(sx>>8)*4,fx=sx&255u,jx=std::min<unsigned>(ix+4,unsigned(c.w-1)*4);
   for(int k=0;k<3;++k){const unsigned u=a[ix+k]*(256-fx)+a[jx+k]*fx,v=b[ix+k]*(256-fx)+b[jx+k]*fx;*out++=uint8_t((u*(256-fy)+v*fy+32768)>>16);}
   *out++=255;
  }
 }
 return true;
}
}
