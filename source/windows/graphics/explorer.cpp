#define NOMINMAX
#define _WIN32_WINNT 0x0A00
#include <windows.h>
#include <shlobj.h>
#include <exdisp.h>
#include <shlguid.h>
#include <wrl/client.h>
using Microsoft::WRL::ComPtr;

// Read only the active Explorer tab. No enumeration of files, history or titles.
static bool viewing(HWND foreground,PCWSTR downloads,PCWSTR inbox, PWSTR output=nullptr, size_t capacity=0) {
 ComPtr<IShellWindows> windows;
 if(FAILED(CoCreateInstance(CLSID_ShellWindows,nullptr,CLSCTX_ALL,IID_PPV_ARGS(&windows))))return false;
 long count=0;
 if(FAILED(windows->get_Count(&count)))return false;
 for(long i=0;i<count;i++){
  VARIANT index={};index.vt=VT_I4;index.lVal=i;
  ComPtr<IDispatch> item;
  ComPtr<IWebBrowser2> browser;
  SHANDLE_PTR handle=0;
  if(FAILED(windows->Item(index,&item))||!item||FAILED(item.As(&browser))||
     FAILED(browser->get_HWND(&handle))||GetAncestor(reinterpret_cast<HWND>(handle),GA_ROOT)!=foreground)continue;
  ComPtr<IServiceProvider> provider;
  ComPtr<IShellBrowser> shell;
  ComPtr<IShellView> view;
  HWND viewWindow=nullptr;
  if(FAILED(item.As(&provider))||FAILED(provider->QueryService(SID_STopLevelBrowser,IID_PPV_ARGS(&shell)))||
     FAILED(shell->QueryActiveShellView(&view))||!view||FAILED(view->GetWindow(&viewWindow))||
     !IsWindowVisible(viewWindow)||GetAncestor(viewWindow,GA_ROOT)!=foreground)continue;
  ComPtr<IFolderView> folder;
  ComPtr<IPersistFolder2> current;
  PIDLIST_ABSOLUTE pidl=nullptr;
  if(FAILED(view.As(&folder))||FAILED(folder->GetFolder(IID_PPV_ARGS(&current)))||
     FAILED(current->GetCurFolder(&pidl))||!pidl)continue;
  PWSTR path=nullptr;
  HRESULT hr=SHGetNameFromIDList(pidl,SIGDN_FILESYSPATH,&path);
  CoTaskMemFree(pidl);
  bool found=SUCCEEDED(hr)&&path&&((output&&wcslen(path)<capacity)||(!output&&(!_wcsicmp(path,downloads)||!_wcsicmp(path,inbox))));
  if(found&&output)wcscpy_s(output,capacity,path);
  CoTaskMemFree(path);
  if(found&&GetForegroundWindow()==foreground&&IsWindowVisible(viewWindow))return true;
 }
 return false;
}
extern "C" __declspec(dllexport) BOOL NX_ViewingDownloads(PCWSTR downloads,PCWSTR inbox){
 HWND active=GetForegroundWindow();
 WCHAR cls[64]={};
 if(!active||IsIconic(active)||!GetClassNameW(active,cls,64)||(_wcsicmp(cls,L"CabinetWClass")&&_wcsicmp(cls,L"ExploreWClass")))return FALSE;
 HRESULT hr=CoInitializeEx(nullptr,COINIT_MULTITHREADED);
 if(FAILED(hr)&&hr!=RPC_E_CHANGED_MODE)return FALSE;
 bool result=viewing(active,downloads,inbox);
 if(SUCCEEDED(hr))CoUninitialize();
 return result;
}

// Resolve the visible tab for a locally enumerated Explorer window only.
extern "C" __declspec(dllexport) BOOL NX_RemoteFolder(HWND h,PWSTR out,UINT size){
 if(GetForegroundWindow()!=h||!out||size<2)return FALSE;
 HRESULT hr=CoInitializeEx(nullptr,COINIT_MULTITHREADED);
 if(FAILED(hr))return FALSE;
 bool ok=viewing(h,nullptr,nullptr,out,size);
 CoUninitialize();return ok;
}
