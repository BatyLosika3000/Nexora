// Called only by the authenticated screen channel. All coordinates refer
// to the primary monitor, never to the virtual desktop or secure desktop.
struct ScreenMasks {vector<RECT> rects;};
bool restrictedScreenWindow(HWND h){
 DWORD pid=0,aff=0;
 GetWindowThreadProcessId(h,&pid);
 if(!pid||pid==GetCurrentProcessId()||(GetWindowDisplayAffinity(h,&aff)&&aff))return true;
 wchar_t name[512]{},path[1024]{};GetWindowTextW(h,name,512);
 if(sensitive(name))return true;
 HANDLE proc=OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION,FALSE,pid);
 if(!proc)return true;
 DWORD len=1024;bool ok=ordinary(proc)&&QueryFullProcessImageNameW(proc,0,path,&len);
 CloseHandle(proc);
 wstring exe=lower(path);exe=exe.substr(exe.find_last_of(L"\\/")+1);
 return !ok||sensitive(exe)||exe.starts_with(L"nexora")||exe==L"credentialuibroker.exe"||exe==L"lockapp.exe"||exe==L"logonui.exe"||exe==L"consent.exe";
}
BOOL CALLBACK maskWindow(HWND h,LPARAM data){
 if(!IsWindowVisible(h)||IsIconic(h)||h==GetShellWindow())return TRUE;
 // The local UI is visible, but restrictedScreenWindow still forbids remote
 // input on consent and pairing surfaces. Never exempt protected windows.
 DWORD owner=0,aff=0;GetWindowThreadProcessId(h,&owner);
 if(!(GetWindowDisplayAffinity(h,&aff)&&aff)){
  wchar_t cls[96]{};
  GetClassNameW(h,cls,96);
  if(owner==GetCurrentProcessId()){
   auto ex=GetWindowLongPtrW(h,GWL_EXSTYLE);
   if(!wcscmp(cls,L"PhoneBridge.EdgeNotice.126")||
      ((ex&WS_EX_TOOLWINDOW)&&(ex&WS_EX_LAYERED)))return TRUE;
  }else if(owner){
   wchar_t title[128]{};
   if(GetWindowTextW(h,title,128)&&!wcscmp(title,L"Nexora")){
    wchar_t mine[2048]{},path[2048]{};DWORD len=2048;
    HANDLE child=OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION,FALSE,owner);
    if(child){
     bool dashboard=ordinary(child)&&GetModuleFileNameW(nullptr,mine,2048)&&
      QueryFullProcessImageNameW(child,0,path,&len)&&!_wcsicmp(mine,path);
     CloseHandle(child);
     if(dashboard)return TRUE;
    }
   }
  }
 }
 DWORD cloaked=0;DwmGetWindowAttribute(h,DWMWA_CLOAKED,&cloaked,sizeof(cloaked));
 RECT r{};
 if(!cloaked&&GetWindowRect(h,&r)&&restrictedScreenWindow(h))
   reinterpret_cast<ScreenMasks*>(data)->rects.push_back(r);
 return TRUE;
}
bool clearFocus(bool typing,bool* missing=nullptr){
 ComPtr<IUIAutomation> u;ComPtr<UI> el;
 if(FAILED(CoCreateInstance(__uuidof(CUIAutomation8),nullptr,CLSCTX_INPROC_SERVER,IID_PPV_ARGS(&u))))return false;
 if(FAILED(u->GetFocusedElement(&el))||!el){if(missing)*missing=true;return false;}
 BOOL pass=TRUE;AutoString id;
 if(FAILED(el->get_CurrentIsPassword(&pass))){if(missing)*missing=true;return false;}
 if(pass)return false;
 if(FAILED(el->get_CurrentAutomationId(&id.val))){if(missing)*missing=true;return false;}
 if(sensitive(id.get()))return false;
 if(typing){
  CONTROLTYPEID type=0;AutoString role;
  el->get_CurrentAriaRole(&role.val);
  if(FAILED(el->get_CurrentControlType(&type))||(type!=UIA_EditControlTypeId&&type!=UIA_DocumentControlTypeId&&!nexora_visual::editRole(lower(role.get()))))return false;
 }
 return true;
}
int desktop(const wstring &op,PCWSTR value,int x,int y,BYTE*out,int cap,HANDLE revoke){
 nxwgc::DpiScope dpi;
 auto valid=[&]{return revoke&&WaitForSingleObject(revoke,0)==WAIT_TIMEOUT&&normal();};
 if(!valid())return 0;
 int sw=GetSystemMetrics(SM_CXSCREEN),sh=GetSystemMetrics(SM_CYSCREEN);
 if(sw<1||sh<1)return 0;
 if(op==L"cursor"){
  POINT p{};if(cap<8||!GetCursorPos(&p)||p.x<0||p.y<0||p.x>=sw||p.y>=sh)return 0;
  p.x=(p.x*10000+sw/2)/sw;p.y=(p.y*10000+sh/2)/sh;memcpy(out,&p,8);return 8;
 }
 HWND fg=GetForegroundWindow();
 if(op==L"screen"){
  int limit=x==960||x==1200?x:1440;int width=min(limit,sw),height=MulDiv(sh,width,sw);
  if(height>limit){height=limit;width=MulDiv(sw,height,sh);}
  if(width<1||height<1||8+width*height*4>cap)return 0;
  ScreenMasks masks;
  if(!EnumWindows(maskWindow,(LPARAM)&masks))return 0;
  auto retry=[&]{out[0]='R';out[1]='T';return 2;};
  bool missing=false;
  if(fg&&!restrictedScreenWindow(fg)&&!clearFocus(false,&missing))return missing?retry():0;
  HDC src=GetDC(nullptr),dc=CreateCompatibleDC(src);
  BITMAPINFO bi{};auto &b=bi.bmiHeader;b.biSize=sizeof(b);b.biWidth=width;b.biHeight=-height;b.biPlanes=1;b.biBitCount=32;
  void *bits=nullptr;HBITMAP bmp=CreateDIBSection(src,&bi,DIB_RGB_COLORS,&bits,nullptr,0);
  bool ok=false;
  if(bmp&&dc&&bits&&src){
   auto old=SelectObject(dc,bmp);
   SetStretchBltMode(dc,HALFTONE);SetBrushOrgEx(dc,0,0,nullptr);
   ok=StretchBlt(dc,0,0,width,height,src,0,0,sw,sh,SRCCOPY|CAPTUREBLT);
   CURSORINFO ci{sizeof(ci),0,nullptr,{}};
   if(y==0&&GetCursorInfo(&ci)&&ci.flags==CURSOR_SHOWING)
    DrawIconEx(dc,MulDiv(ci.ptScreenPos.x,width,sw),MulDiv(ci.ptScreenPos.y,height,sh),ci.hCursor,20,20,0,nullptr,DI_NORMAL);
   for(auto r:masks.rects){
    RECT m{MulDiv(r.left,width,sw)-2,MulDiv(r.top,height,sh)-2,MulDiv(r.right,width,sw)+2,MulDiv(r.bottom,height,sh)+2};
    if(!FillRect(dc,&m,(HBRUSH)GetStockObject(BLACK_BRUSH)))ok=false;
   }
   GdiFlush();
   if(ok){memcpy(out,&width,4);memcpy(out+4,&height,4);memcpy(out+8,bits,width*height*4);}
   SelectObject(dc,old);
  }
  if(bmp)DeleteObject(bmp);if(dc)DeleteDC(dc);if(src)ReleaseDC(nullptr,src);
  if(!valid())return 0;
  if(!ok||fg!=GetForegroundWindow())return retry();
  if(fg&&!restrictedScreenWindow(fg)&&!clearFocus(false,&missing))return missing?retry():0;
  return 8+width*height*4;
 }
 if(op==L"type"||op==L"enter"||op==L"erase"){
  if(!fg||restrictedScreenWindow(fg)||!clearFocus(true))return 0;
  wstring text=value;
  if(op!=L"type")text=L" ";
  if(text.empty()||text.size()>1024)return 0;
  vector<INPUT> events;
  for(wchar_t c:text){
   if(c<32||c==127)return 0;
   for(int i=0;i<2;++i){
    INPUT k{};k.type=INPUT_KEYBOARD;k.ki.dwFlags=i?KEYEVENTF_KEYUP:0;
    if(op==L"type"){k.ki.wScan=c;k.ki.dwFlags|=KEYEVENTF_UNICODE;}
    else k.ki.wVk=op==L"enter"?VK_RETURN:VK_BACK;
    events.push_back(k);
   }
  }
  for(int key:{VK_CONTROL,VK_MENU,VK_LWIN,VK_RWIN,VK_SHIFT})if(GetAsyncKeyState(key)&0x8000)return 0;
  return valid()&&fg==GetForegroundWindow()&&SendInput(UINT(events.size()),events.data(),sizeof(INPUT))==events.size();
 }
 if(x<0||x>=10000||y<0||y>=10000)return 0;
 POINT p{min(sw-1,(x*sw+5000)/10000),min(sh-1,(y*sh+5000)/10000)};
 POINT current{};if(!GetCursorPos(&current))return 0;
 if(op==L"dragMove"||op==L"move"){
  int vw=GetSystemMetrics(SM_CXVIRTUALSCREEN),vh=GetSystemMetrics(SM_CYVIRTUALSCREEN);
  if(vw<=0||vh<=0)return 0;
  INPUT k{};k.type=INPUT_MOUSE;
  k.mi.dx=LONG(((int64_t(p.x)-GetSystemMetrics(SM_XVIRTUALSCREEN))*65536+32768)/vw);
  k.mi.dy=LONG(((int64_t(p.y)-GetSystemMetrics(SM_YVIRTUALSCREEN))*65536+32768)/vh);
  k.mi.dwFlags=MOUSEEVENTF_MOVE|MOUSEEVENTF_ABSOLUTE|MOUSEEVENTF_VIRTUALDESK;
  if(op==L"dragMove")k.mi.dwFlags|=MOUSEEVENTF_MOVE_NOCOALESCE;
  return valid()&&SendInput(1,&k,sizeof(k))==1;
 }
 
 HWND target=GetAncestor(WindowFromPoint(p),GA_ROOT);
 if(!target||restrictedScreenWindow(target)||!valid()||GetAncestor(WindowFromPoint(p),GA_ROOT)!=target)return 0;
 if((current.x!=p.x||current.y!=p.y)&&!SetCursorPos(p.x,p.y))return 0;
 INPUT keys[2]{};
 for(auto &k:keys)k.type=INPUT_MOUSE;
 if(op==L"wheelUp"||op==L"wheelDown"){
  keys[0].mi.dwFlags=MOUSEEVENTF_WHEEL;keys[0].mi.mouseData=op==L"wheelUp"?120:-120;
  return SendInput(1,keys,sizeof(INPUT))==1;
 }
 if(op==L"pressLeft"){
  if(GetAsyncKeyState(VK_LBUTTON)&0x8000)return 0;
  keys[0].mi.dwFlags=MOUSEEVENTF_LEFTDOWN;return valid()&&SendInput(1,keys,sizeof(INPUT))==1;
 }
 if(op!=L"click"&&op!=L"right")return 0;
 keys[0].mi.dwFlags=op==L"right"?MOUSEEVENTF_RIGHTDOWN:MOUSEEVENTF_LEFTDOWN;
 keys[1].mi.dwFlags=op==L"right"?MOUSEEVENTF_RIGHTUP:MOUSEEVENTF_LEFTUP;
 return SendInput(2,keys,sizeof(INPUT))==2;
}
