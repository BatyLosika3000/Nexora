#define _WIN32_WINNT 0x0A00
#define WINVER 0x0A00
#define NOMINMAX
#include <windows.h>
#include <d3d11.h>
#include <d2d1_1.h>
#include <dcomp.h>
#include <wrl/client.h>
#include <new>
#include <cstdint>
using Microsoft::WRL::ComPtr;
#define TRY(expr) do {HRESULT hr_=(expr); if(FAILED(hr_))return hr_;}while(false)
struct Frame {
 UINT w,h;
 float height, opacity, background, rim, scale;
 UINT colors[5];
 D2D1_POINT_2F points[194];
};
static_assert(sizeof(Frame)==1600);
struct Panel {
 ComPtr<ID3D11Device> gpu;
 ComPtr<ID2D1Factory1> factory;
 ComPtr<ID2D1Device> device;
 ComPtr<IDCompositionDesktopDevice> comp;
 ComPtr<IDCompositionTarget> target;
 ComPtr<IDCompositionVisual2> root;
 ComPtr<IDCompositionSurface> surface;
 ComPtr<ID2D1Bitmap1> bitmap;
 UINT width=0,height=0;
 HRESULT init(HWND hwnd) {
  TRY(D3D11CreateDevice(nullptr,D3D_DRIVER_TYPE_HARDWARE,nullptr,D3D11_CREATE_DEVICE_BGRA_SUPPORT,nullptr,0,D3D11_SDK_VERSION,&gpu,nullptr,nullptr));
  ComPtr<IDXGIDevice> dx;
  TRY(gpu.As(&dx));
  TRY(D2D1CreateFactory(D2D1_FACTORY_TYPE_SINGLE_THREADED,IID_PPV_ARGS(&factory)));
  TRY(factory->CreateDevice(dx.Get(),&device));
  TRY(DCompositionCreateDevice2(device.Get(),IID_PPV_ARGS(&comp)));
  TRY(comp->CreateTargetForHwnd(hwnd,TRUE,&target));
  TRY(comp->CreateVisual(&root));
  return target->SetRoot(root.Get());
 }
 HRESULT paint(ID2D1DeviceContext* dc,const Frame& f,const BYTE* pixels,POINT offset) {
  dc->SetDpi(96,96);
  dc->SetTransform(D2D1::Matrix3x2F::Translation(float(offset.x),float(offset.y)));
  dc->Clear(D2D1::ColorF(0u,0.f));
  if(f.opacity<=0||f.height<=0)return S_OK;
  if(!bitmap){
   D2D1_BITMAP_PROPERTIES1 props={};
   props.pixelFormat={DXGI_FORMAT_B8G8R8A8_UNORM,D2D1_ALPHA_MODE_PREMULTIPLIED};
   props.dpiX=props.dpiY=96;
   TRY(dc->CreateBitmap({width,height},pixels,width*4,&props,&bitmap));
  } else {TRY(bitmap->CopyFromMemory(nullptr,pixels,width*4));}
  ComPtr<ID2D1PathGeometry> path;
  ComPtr<ID2D1GeometrySink> sink;
  TRY(factory->CreatePathGeometry(&path));
  TRY(path->Open(&sink));
  sink->BeginFigure(f.points[0],D2D1_FIGURE_BEGIN_FILLED);
  sink->AddLines(f.points+1,193);
  sink->EndFigure(D2D1_FIGURE_END_CLOSED);
  TRY(sink->Close());
  D2D1_GRADIENT_STOP stops[5];
  for(int i=0;i<5;i++)stops[i]={i*.25f,D2D1::ColorF(f.colors[i],f.background)};
  ComPtr<ID2D1GradientStopCollection> colors;
  TRY(dc->CreateGradientStopCollection(stops,5,D2D1_GAMMA_2_2,D2D1_EXTEND_MODE_CLAMP,&colors));
  ComPtr<ID2D1LinearGradientBrush> fill;
  D2D1_LINEAR_GRADIENT_BRUSH_PROPERTIES gradient={{0,0},{0,f.height}};
  TRY(dc->CreateLinearGradientBrush(&gradient,nullptr,colors.Get(),&fill));
  ComPtr<ID2D1SolidColorBrush> rim;
  TRY(dc->CreateSolidColorBrush(D2D1::ColorF(0xffffffu,f.rim*f.background*.55f),&rim));
  D2D1_LAYER_PARAMETERS1 layer={};
  layer.contentBounds={0,0,float(width),float(height)};
  layer.geometricMask=path.Get();
  layer.maskAntialiasMode=D2D1_ANTIALIAS_MODE_PER_PRIMITIVE;
  layer.maskTransform=D2D1::Matrix3x2F::Identity();
  layer.opacity=f.opacity;
  dc->PushLayer(&layer,nullptr);
  dc->FillRectangle(layer.contentBounds,fill.Get());
  if(f.rim>0){
   dc->PushAxisAlignedClip({0,2*f.scale,float(width),float(height)},D2D1_ANTIALIAS_MODE_PER_PRIMITIVE);
   dc->DrawGeometry(path.Get(),rim.Get(),1.7f*f.scale);
   dc->PopAxisAlignedClip();
  }
  dc->DrawBitmap(bitmap.Get(),nullptr,1.f,D2D1_INTERPOLATION_MODE_NEAREST_NEIGHBOR,nullptr,nullptr);
  dc->PopLayer();
  return S_OK;
 }
 HRESULT draw(const Frame& f,const BYTE* pixels){
  if(width!=f.w||height!=f.h){
   bitmap.Reset();surface.Reset();
   width=f.w;height=f.h;
   TRY(comp->CreateSurface(width,height,DXGI_FORMAT_B8G8R8A8_UNORM,DXGI_ALPHA_MODE_PREMULTIPLIED,&surface));
   TRY(root->SetContent(surface.Get()));
  }
  POINT offset={};
  ComPtr<ID2D1DeviceContext> dc;
  TRY(surface->BeginDraw(nullptr,IID_PPV_ARGS(&dc),&offset));
  HRESULT painted=paint(dc.Get(),f,pixels,offset);
  dc.Reset();
  TRY(surface->EndDraw());
  TRY(painted);
  return comp->Commit();
 }
};
extern "C" __declspec(dllexport) Panel* NX_Open(HWND window){
 auto p=new(std::nothrow) Panel;
 if(p&&FAILED(p->init(window))){delete p;return nullptr;}
 return p;
}
extern "C" __declspec(dllexport) HRESULT NX_Draw(Panel* p,const Frame* f,const BYTE* pixels){
 if(!p||!f||!pixels||!f->w||!f->h||f->w>8192||f->h>8192)return E_INVALIDARG;
 return p->draw(*f,pixels);
}
extern "C" __declspec(dllexport) void NX_Close(Panel* p){delete p;}
