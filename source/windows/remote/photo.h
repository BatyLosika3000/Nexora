extern "C" __declspec(dllexport) int NX_Photo(HWND owner,BYTE *data,int cap,int write){
 if(!owner||!data||cap<8||!OpenClipboard(owner))return 0;
 int result=0;
 if(write){
  int w=0,h=0;memcpy(&w,data,4);memcpy(&h,data+4,4);
  if(w>0&&h>0&&int64_t(w)*h<=16000000&&8+4*w*h==cap){
   HGLOBAL block=GlobalAlloc(GMEM_MOVEABLE|GMEM_ZEROINIT,sizeof(BITMAPINFOHEADER)+cap-8);
   auto b=(BITMAPINFOHEADER*)GlobalLock(block);
   if(b){
    b->biSize=sizeof(*b);b->biWidth=w;b->biHeight=h;b->biPlanes=1;b->biBitCount=32;
    for(int y=0;y<h;y++)memcpy((BYTE*)(b+1)+4*w*y,data+8+4*w*(h-1-y),4*w);
    GlobalUnlock(block);
    if(EmptyClipboard()&&SetClipboardData(CF_DIB,block)){result=1;block=nullptr;}
   }
   if(block)GlobalFree(block);
  }
 }else{
  HBITMAP image=(HBITMAP)GetClipboardData(CF_BITMAP);BITMAP meta{};
  if(image&&GetObjectW(image,sizeof(meta),&meta)){
   int w=meta.bmWidth,h=meta.bmHeight;
   if(w>0&&h>0&&int64_t(w)*h<=16000000){
    result=8+4*w*h;
    if(cap>=result){
     BITMAPINFO bi{};auto&b=bi.bmiHeader;b.biSize=sizeof(b);b.biWidth=w;b.biHeight=-h;b.biPlanes=1;b.biBitCount=32;
     HDC dc=GetDC(nullptr);
     if(!dc||GetDIBits(dc,image,0,h,data+8,&bi,DIB_RGB_COLORS)!=h)result=0;
     if(dc)ReleaseDC(nullptr,dc);
     memcpy(data,&w,4);memcpy(data+4,&h,4);
    }
   }else result=-1;
  }
 }
 CloseClipboard();return result;
}
