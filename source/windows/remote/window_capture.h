// One selected window, Windows Graphics Capture. No display capture, desktop
// DC fallback, border suppression, cursor capture, output file or clipboard.
#pragma once
#include <d3d11.h>
#include <dxgi.h>
#include <windows.graphics.capture.interop.h>
#include <windows.graphics.directx.direct3d11.interop.h>
#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Graphics.Capture.h>
#include <winrt/Windows.Graphics.DirectX.Direct3D11.h>
#include <mutex>
#include <memory>
#include <string>
#include <chrono>
#include <cstring>
#include "frame_geometry.h"

namespace nxwgc {
namespace W = winrt::Windows;
namespace Cap = W::Graphics::Capture;
namespace DX = W::Graphics::DirectX;
using winrt::check_hresult;
struct Runtime {
 HRESULT hr=RoInitialize(RO_INIT_MULTITHREADED);
 ~Runtime(){if(SUCCEEDED(hr))RoUninitialize();}
};
struct DpiScope {
 DPI_AWARENESS_CONTEXT old = SetThreadDpiAwarenessContext(DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2);
 ~DpiScope() {if (old) SetThreadDpiAwarenessContext(old);}
};
inline int reason(BYTE *out,int n,char code){if(!out||n<1)return 0;out[0]=BYTE(code);return 1;}
struct MtaLease {
 // Go can enter this DLL on a different worker on each request. Agile WGC
 // objects outlive one call, so do not allow the process MTA to disappear
 // between polls. This member is destroyed after the COM/D3D members.
 CO_MTA_USAGE_COOKIE cookie=nullptr;
 MtaLease(){check_hresult(CoIncrementMTAUsage(&cookie));}
 ~MtaLease(){if(cookie)CoDecrementMTAUsage(cookie);}
 MtaLease(const MtaLease&)=delete;
 MtaLease& operator=(const MtaLease&)=delete;
};
struct Stream {
 MtaLease runtime;
 HWND hwnd;
 HANDLE grant;
 std::wstring token,stamp;
 winrt::com_ptr<ID3D11Device> d3;
 winrt::com_ptr<ID3D11DeviceContext> context;
 winrt::com_ptr<ID3D11Texture2D> staging;
 DX::Direct3D11::IDirect3DDevice device{nullptr};
 Cap::GraphicsCaptureItem item{nullptr};
 Cap::Direct3D11CaptureFramePool pool{nullptr};
 Cap::GraphicsCaptureSession session{nullptr};
 W::Graphics::SizeInt32 size{};
 int width=0,height=0;
 Stream(HWND h,HANDLE g,const wchar_t* t,const wchar_t* s):hwnd(h),grant(g),token(t),stamp(s){}
 bool matches(HANDLE g, HWND h,const wchar_t* t,const wchar_t* s)const {
  return grant==g&&hwnd==h&&token==t&&stamp==s;
 }
 ~Stream(){try{if(session)session.Close();}catch(...){}try{if(pool)pool.Close();}catch(...){}}
 char open() {
  if(!Cap::GraphicsCaptureSession::IsSupported()) return 'U';
  auto factory=winrt::get_activation_factory<Cap::GraphicsCaptureItem, IGraphicsCaptureItemInterop>();
  check_hresult(factory->CreateForWindow(hwnd,winrt::guid_of<Cap::GraphicsCaptureItem>(),winrt::put_abi(item)));
  size=item.Size();if(!nxframe::safeSize(size.Width,size.Height))return 'S';
  auto makeDevice=[&](D3D_DRIVER_TYPE type){return D3D11CreateDevice(nullptr,type,nullptr,D3D11_CREATE_DEVICE_BGRA_SUPPORT,nullptr,0,D3D11_SDK_VERSION,d3.put(),nullptr,context.put());};
  if(FAILED(makeDevice(D3D_DRIVER_TYPE_HARDWARE))){d3=nullptr;context=nullptr;check_hresult(makeDevice(D3D_DRIVER_TYPE_WARP));}
  winrt::com_ptr<::IInspectable> obj;
  check_hresult(CreateDirect3D11DeviceFromDXGIDevice(d3.as<IDXGIDevice>().get(),obj.put()));
  device=obj.as<DX::Direct3D11::IDirect3DDevice>();
  pool=Cap::Direct3D11CaptureFramePool::CreateFreeThreaded(device,DX::DirectXPixelFormat::B8G8R8A8UIntNormalized,2,size);
  session=pool.CreateCaptureSession(item);
  if(auto opt=session.try_as<Cap::IGraphicsCaptureSession2>())opt.IsCursorCaptureEnabled(false);
  try{if(auto opt=session.try_as<Cap::IGraphicsCaptureSession5>())opt.MinUpdateInterval(std::chrono::milliseconds(160));}catch(const winrt::hresult_error&){/* optional performance hint */}
  if(auto opt=session.try_as<Cap::IGraphicsCaptureSession6>())opt.IncludeSecondaryWindows(false);
  session.StartCapture();return 0;
 }
 int read(BYTE* out,int n,int64_t permitFrom,bool initial) {
  // Pool buffers may predate this foreground/privacy check. Never expose
  // a queued image of an earlier window state. Frame timestamps use QPC.
  const auto deadline=GetTickCount64()+(initial?1000:240);
  Cap::Direct3D11CaptureFrame f{nullptr};
  while(true){
   if(WaitForSingleObject(grant,0)!=WAIT_TIMEOUT||GetForegroundWindow()!=hwnd)return reason(out,n,'F');
   f=pool.TryGetNextFrame();
   if(f&&f.SystemRelativeTime().count()>=permitFrom)break;
   if(f){f.Close();f=nullptr;}
   if(GetTickCount64()>=deadline)return reason(out,n,'W');
   if(WaitForSingleObject(grant,8)!=WAIT_TIMEOUT)return reason(out,n,'P');
  }
  auto current=f.ContentSize();
  if(!nxframe::safeSize(current.Width,current.Height))return reason(out,n,'S');
  if(current.Width!=size.Width||current.Height!=size.Height) {
   f.Close();pool.Recreate(device,DX::DirectXPixelFormat::B8G8R8A8UIntNormalized,2,current);size=current;return reason(out,n,'W');
  }
  winrt::com_ptr<ID3D11Texture2D> texture;
  auto access=f.Surface().as<::Windows::Graphics::DirectX::Direct3D11::IDirect3DDxgiInterfaceAccess>();
  check_hresult(access->GetInterface(__uuidof(ID3D11Texture2D),texture.put_void()));
  D3D11_TEXTURE2D_DESC desc{};texture->GetDesc(&desc);
  if(desc.Width<(UINT)current.Width||desc.Height<(UINT)current.Height||desc.Format!=DXGI_FORMAT_B8G8R8A8_UNORM)return reason(out,n,'G');
  RECT cr{},fr{},wr{};POINT p{};
  if(!GetClientRect(hwnd,&cr)||!ClientToScreen(hwnd,&p)||!GetWindowRect(hwnd,&wr))return reason(out,n,'G');
  nxframe::Rect client{int(p.x),int(p.y),int(p.x+cr.right),int(p.y+cr.bottom)};
  auto rect=[](RECT r)->nxframe::Rect{return {int(r.left),int(r.top),int(r.right),int(r.bottom)};};
  nxframe::Crop crop{};
  bool ok=SUCCEEDED(DwmGetWindowAttribute(hwnd,DWMWA_EXTENDED_FRAME_BOUNDS,&fr,sizeof(fr)))&&nxframe::crop(current.Width,current.Height,client,rect(fr),crop);
  if(!ok)ok=nxframe::crop(current.Width,current.Height,client,rect(wr),crop);
  if(!ok)ok=nxframe::crop(current.Width,current.Height,client,client,crop);
  if(!ok)return reason(out,n,'G');
  const int bytes=crop.ow*crop.oh*4;
  if(n<8+bytes)return reason(out,n,'S');
  if(!staging||width!=crop.w||height!=crop.h){
   D3D11_TEXTURE2D_DESC dst{};
   dst.Width=crop.w;dst.Height=crop.h;dst.ArraySize=1;dst.MipLevels=1;dst.Format=DXGI_FORMAT_B8G8R8A8_UNORM;
   dst.SampleDesc.Count=1;dst.Usage=D3D11_USAGE_STAGING;dst.CPUAccessFlags=D3D11_CPU_ACCESS_READ;
   winrt::com_ptr<ID3D11Texture2D> next;check_hresult(d3->CreateTexture2D(&dst,nullptr,next.put()));staging=std::move(next);width=crop.w;height=crop.h;
  }
  D3D11_BOX src{(UINT)crop.x,(UINT)crop.y,0,(UINT)(crop.x+crop.w),(UINT)(crop.y+crop.h),1};
  context->CopySubresourceRegion(staging.get(),0,0,0,0,texture.get(),0,&src);
  D3D11_MAPPED_SUBRESOURCE mapped{};check_hresult(context->Map(staging.get(),0,D3D11_MAP_READ,0,&mapped));
  ok=nxframe::resize((const uint8_t*)mapped.pData,mapped.RowPitch,crop,out+8,n-8);
  context->Unmap(staging.get(),0);
  if(!ok)return reason(out,n,'S');
  std::memcpy(out,&crop.ow,4);std::memcpy(out+4,&crop.oh,4);return bytes+8;
 }
};
inline std::mutex guard;
inline std::unique_ptr<Stream> current;
inline void stop(HANDLE grant,HWND h,const wchar_t* token,const wchar_t* stamp){
 Runtime rt; if(FAILED(rt.hr)&&rt.hr!=RPC_E_CHANGED_MODE)return;
 std::scoped_lock lock(guard);
 if(current&&current->matches(grant,h,token,stamp))current.reset();
}
inline int frame(HANDLE grant,HWND h,const wchar_t* token,const wchar_t* stamp,BYTE* out,int n){
 if(!grant||!token||!*token)return reason(out,n,'P');
 Runtime rt; if(FAILED(rt.hr))return reason(out,n,'C');
 std::scoped_lock lock(guard);
 DpiScope dpi;
 try {
  LARGE_INTEGER q{},hz{};if(!QueryPerformanceCounter(&q)||!QueryPerformanceFrequency(&hz)||hz.QuadPart<=0)return reason(out,n,'C');
  const int64_t permitFrom=(q.QuadPart/hz.QuadPart)*10000000+(q.QuadPart%hz.QuadPart)*10000000/hz.QuadPart;
  const bool initial=!current||!current->matches(grant,h,token,stamp);
  if(initial){
   current.reset();
   auto stream=std::make_unique<Stream>(h,grant,token,stamp);
   if(char why=stream->open())return reason(out,n,why);
   current=std::move(stream);
  }
  return current->read(out,n,permitFrom,initial);
 }catch(const winrt::hresult_error& e){
  current.reset();
  if(e.code()==E_ACCESSDENIED)return reason(out,n,'P');
  if(e.code()==REGDB_E_CLASSNOTREG||e.code()==E_NOINTERFACE)return reason(out,n,'U');
  return reason(out,n,'C');
 }catch(...){current.reset();return reason(out,n,'C');}
}
}
