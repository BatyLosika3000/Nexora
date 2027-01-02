// Remote Apps. All HWNDs and UIA identifiers originate on this PC.
// Calls run on an MTA worker, never the main message pump.
#define NOMINMAX
#define _WIN32_WINNT 0x0A00
#include <windows.h>
#include <wtsapi32.h>
#include <dwmapi.h>
#include <shlobj.h>
#include <uiautomation.h>
#include <wrl/client.h>
#include <algorithm>
#include <string>
#include <vector>
#include <cwctype>
#include "visual_budget.h"
#include "uia_policy.h"
#include "chrome_trust.h"
#include <cstring>
#include "window_capture.h"

namespace {
using namespace std;
using Microsoft::WRL::ComPtr;
using UI = IUIAutomationElement;

struct Apartment {
  HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
  ~Apartment() {
    if (SUCCEEDED(hr))
      CoUninitialize();
  }
};
struct AutoString {
  BSTR val = nullptr;
  ~AutoString() { SysFreeString(val); }
  wstring get() { return val ? wstring(val, min<size_t>(SysStringLen(val), 200)) : L""; }
};
wstring clean(wstring s) {
  for (auto &c : s)
    if (c < 32 || (c >= 0x202a && c <= 0x202e))
      c = L' ';
  return s;
}
wstring lower(wstring s) {
  if (!s.empty())
    CharLowerBuffW(s.data(), DWORD(s.size()));
  return s;
}
bool sensitive(wstring s) {
  s = lower(s);
  for (auto word : {L"password",
                    L"passwd",
                    L"парол",
                    L"введите пин",
                    L"secure desktop",
                    L"one-time code",
                    L"verification code",
                    L"код подтверждения",
                    L"credentials",
                    L"sign in",
                    L"вход в учетную",
                    L"private browsing",
                    L"инкогнито",
                    L"inprivate",
                    L"incognito",
                    L"bitwarden",
                    L"keepass",
                    L"1password",
                    L"authenticator",
                    L"vault",
                    L"windows security"})
    if (s.find(word) != wstring::npos)
      return true;
  return false;
}
bool normal() {
  HDESK d = OpenInputDesktop(0, FALSE, DESKTOP_READOBJECTS);
  if (!d)
    return false;
  wchar_t name[96] = {};
  DWORD n = 0;
  bool ok = GetUserObjectInformationW(d, UOI_NAME, name, sizeof(name), &n) && !_wcsicmp(name, L"Default");
  CloseDesktop(d);
  if (!ok)
    return false;
  LPWSTR data = nullptr;
  if (!WTSQuerySessionInformationW(WTS_CURRENT_SERVER_HANDLE, WTS_CURRENT_SESSION, WTSSessionInfoEx, &data,
                                   &n) ||
      !data)
    return false;
  auto a = reinterpret_cast<WTSINFOEXW *>(data);
  ok = n >= sizeof(WTSINFOEXW) && a->Level == 1 && a->Data.WTSInfoExLevel1.SessionState == WTSActive &&
       a->Data.WTSInfoExLevel1.SessionFlags == 1;
  WTSFreeMemory(data);
  return ok;
}
bool ordinary(HANDLE proc) {
  HANDLE tok = nullptr;
  if (!OpenProcessToken(proc, TOKEN_QUERY, &tok))
    return false;
  DWORD n = 0;
  TOKEN_ELEVATION elevation{};
  bool ok = GetTokenInformation(tok, TokenElevation, &elevation, sizeof(elevation), &n) &&
            !elevation.TokenIsElevated;
  alignas(void *) BYTE storage[256] = {};
  if (ok && GetTokenInformation(tok, TokenIntegrityLevel, storage, sizeof(storage), &n)) {
    PSID sid = reinterpret_cast<TOKEN_MANDATORY_LABEL *>(storage)->Label.Sid;
    ok = IsValidSid(sid) && *GetSidSubAuthorityCount(sid) > 0 &&
         *GetSidSubAuthority(sid, *GetSidSubAuthorityCount(sid) - 1) < SECURITY_MANDATORY_HIGH_RID;
  } else
    ok = false;
  CloseHandle(tok);
  return ok;
}
struct Win {
  HWND h;
  DWORD pid = 0;
  wstring path, exe, title, stamp;
  explicit Win(HWND w) : h(w) {}
  bool check() {
    if (!IsWindowVisible(h) || GetAncestor(h, GA_ROOT) != h || h == GetShellWindow() ||
        GetWindow(h, GW_OWNER) || (GetWindowLongPtrW(h, GWL_EXSTYLE) & WS_EX_TOOLWINDOW))
      return false;
    DWORD cloaked = 0, affinity = 0;
    if ((SUCCEEDED(DwmGetWindowAttribute(h, DWMWA_CLOAKED, &cloaked, sizeof(cloaked))) && cloaked) ||
        (GetWindowDisplayAffinity(h, &affinity) && affinity != WDA_NONE))
      return false;
    if (!GetWindowThreadProcessId(h, &pid) || !pid || pid == GetCurrentProcessId())
      return false;
    wchar_t cls[128] = {}, name[512] = {}, full[2048] = {};
    if (!GetClassNameW(h, cls, 128) || !wcscmp(cls, L"#32770") ||
        !wcscmp(cls, L"Windows.UI.Core.CoreWindow") || !GetWindowTextW(h, name, 512))
      return false;
    title = clean(name);
    if (sensitive(title))
      return false;
    HANDLE proc = OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION, FALSE, pid);
    if (!proc)
      return false;
    FILETIME t = {}, b = {}, c = {}, e = {};
    DWORD n = 2048;
    bool ok = ordinary(proc) && QueryFullProcessImageNameW(proc, 0, full, &n) &&
              GetProcessTimes(proc, &t, &b, &c, &e);
    CloseHandle(proc);
    if (!ok)
      return false;
    path = full;
    exe = lower(path.substr(path.find_last_of(L"\\/") + 1));
    stamp = to_wstring(pid) + L"." + to_wstring(t.dwHighDateTime) + L"." + to_wstring(t.dwLowDateTime);
    if (sensitive(exe) || exe.find(L"nexora") == 0)
      return false;
    for (auto x : {L"consent.exe", L"credentialuibroker.exe", L"lockapp.exe", L"logonui.exe", L"winlogon.exe",
                   L"mstsc.exe", L"cmd.exe", L"powershell.exe", L"pwsh.exe", L"windowsterminal.exe",
                   L"conhost.exe", L"taskmgr.exe", L"regedit.exe", L"mshta.exe", L"securityhealthsystray.exe",
                   L"systemsettings.exe", L"mmc.exe", L"wscript.exe", L"cscript.exe"})
      if (exe == x)
        return false;
    if (exe == L"explorer.exe" && wcscmp(cls, L"CabinetWClass") && wcscmp(cls, L"ExploreWClass"))
      return false;
    return true;
  }
  bool browser() const {
    return exe == L"chrome.exe" || exe == L"msedge.exe" || exe == L"firefox.exe" || exe == L"brave.exe" ||
           exe == L"opera.exe" || exe == L"browser.exe";
  }
  bool current() const {
    Win v(h);
    return normal() && v.check() && v.stamp == stamp && v.path == path;
  }
  bool foreground() const {
    return GetForegroundWindow() == h && !IsIconic(h) && IsWindowEnabled(h) && current();
  }
};
BOOL CALLBACK enumerate(HWND h, LPARAM p) {
  try {
    Win w(h);
    if (!w.check())
      return TRUE;
    wstring &s = *reinterpret_cast<wstring *>(p);
    s += to_wstring((uintptr_t)h) + L"\t" + w.stamp + L"\t" + clean(w.path) + L"\t" +
         (w.browser() ? w.exe : w.title) + L"\t" +
         (IsIconic(h)                  ? L"min"
          : GetForegroundWindow() == h ? L"active"
          : IsZoomed(h)                ? L"max"
                                       : L"open") +
         L"\t" +
         (w.browser()                ? L"browser"
          : w.exe == L"explorer.exe" ? L"explorer"
                                     : L"app") +
         L"\n";
    return s.size() < 48000;
  } catch (...) {
    return FALSE;
  }
}
template <typename T> ComPtr<T> pattern(UI *e, PATTERNID id) {
  ComPtr<T> p;
  e->GetCurrentPatternAs(id, __uuidof(T), reinterpret_cast<void **>(p.GetAddressOf()));
  return p;
}
wstring reference(UI *e, int type, const wstring &label) {
  SAFEARRAY *a = nullptr;
  if (FAILED(e->GetRuntimeId(&a)) || !a)
    return {};
  LONG lo = 0, hi = -1;
  wstring key;
  if (SafeArrayGetDim(a) == 1 && SafeArrayGetElemsize(a) == 4 && SUCCEEDED(SafeArrayGetLBound(a, 1, &lo)) &&
      SUCCEEDED(SafeArrayGetUBound(a, 1, &hi)) && hi >= lo && hi - lo < 32) {
    for (LONG i = lo; i <= hi; i++) {
      LONG v = 0;
      if (FAILED(SafeArrayGetElement(a, &i, &v))) {
        key.clear();
        break;
      }
      key += to_wstring(v) + L".";
    }
  }
  SafeArrayDestroy(a);
  if (key.empty())
    return {};
  return key + to_wstring(type) + L"." + to_wstring(hash<wstring>{}(label));
}
#include "screen.h"
struct Tree {
  Win &w;
  ComPtr<IUIAutomation> u;
  ComPtr<IUIAutomationTreeWalker> walker;
  // Snapshot metadata only. Never cache or request Text, Value, or Name in bulk.
  ComPtr<IUIAutomationCacheRequest> cache;
  bool partial = false;
  // A rendered document can belong to a WebView2 child in another process.
  // Admit only observed child HWNDs under this exact app root. Never follow
  // arbitrary providers into a different desktop, process or top-level window.
  vector<pair<HWND,DWORD>> hosts;
  ComPtr<IUIAutomationCondition> raw;
  bool privateField=false;
  RECT client{};
  wstring normalizedBox(UI *el) const {
    RECT r{};
    LONG width=client.right-client.left,height=client.bottom-client.top;
    if(width<=0||height<=0||FAILED(cache?el->get_CachedBoundingRectangle(&r):el->get_CurrentBoundingRectangle(&r)))return {};
    RECT v{};
    if(!IntersectRect(&v,&r,&client))return {};
    auto coord=[](int value,int origin,int size){return to_wstring((int64_t(value)-origin)*10000/size);};
    return coord(v.left,client.left,width)+L","+coord(v.top,client.top,height)+L","+
           coord(v.right,client.left,width)+L","+coord(v.bottom,client.top,height);
  }
  unsigned useful=0;
  bool sawDocument=false;
  vector<HWND> scannedHosts;
  void rememberHost(UI *el) {
    UIA_HWND native=nullptr;
    if(hosts.empty() || !cache || FAILED(el->get_CachedNativeWindowHandle(&native)) || !native)return;
    for(auto h:hosts)if(native==h.first){scannedHosts.push_back(h.first);break;}
  }
  bool cancelled() const { return cancel && WaitForSingleObject(cancel,0)!=WAIT_TIMEOUT; }
  static BOOL CALLBACK collect(HWND child, LPARAM data) {
    auto &tree=*reinterpret_cast<Tree*>(data);
    if(tree.hosts.size()>=24||tree.cancelled())return FALSE;
    if(GetAncestor(child,GA_ROOT)!=tree.w.h||!IsWindowVisible(child))return TRUE;
    wchar_t cls[160]{};
    if(!GetClassNameW(child,cls,160))return TRUE;
    bool render=!wcscmp(cls,L"Chrome_RenderWidgetHostHWND");
    bool embedded=render || !wcsncmp(cls,L"Chrome_WidgetWin_",17) ||
      !wcscmp(cls,L"Windows.UI.Core.CoreWindow") || !wcscmp(cls,L"Microsoft.UI.Content.DesktopChildSiteBridge");
    if(!embedded)return TRUE;
    DWORD pid=0,appSession=0,session=0;
    if(!GetWindowThreadProcessId(child,&pid)||!pid||pid==GetCurrentProcessId())return TRUE;
    if(pid!=tree.w.pid){
      if(!ProcessIdToSessionId(tree.w.pid,&appSession)||!ProcessIdToSessionId(pid,&session)||session!=appSession)return TRUE;
      HANDLE p=OpenProcess(PROCESS_QUERY_LIMITED_INFORMATION,FALSE,pid);
      if(!p)return TRUE;
      wchar_t path[2048]{}; DWORD len=2048;
      bool ok=ordinary(p)&&QueryFullProcessImageNameW(p,0,path,&len);
      CloseHandle(p);if(!ok)return TRUE;
      wstring bin=lower(path);
      if(bin!=lower(tree.w.path) && bin.substr(bin.find_last_of(L"\\/")+1)!=L"msedgewebview2.exe")return TRUE;
    }
    if(render)tree.hosts.emplace(tree.hosts.begin(),child,pid);
    else tree.hosts.emplace_back(child,pid);
    return TRUE;
  }
  bool belongs(DWORD pid) const {
    if(pid==w.pid)return true;
    for(auto h:hosts){
      DWORD actual=0;
      if(pid==h.second&&GetAncestor(h.first,GA_ROOT)==w.h&&IsWindowVisible(h.first)&&
         GetWindowThreadProcessId(h.first,&actual)&&actual==pid)return true;
    }
    return false;
  }
  bool currentEditor(UI *el) const {
    BOOL pw=TRUE,enabled=FALSE,off=TRUE;int owner=0;
    return !cancelled() && w.foreground() &&
      SUCCEEDED(el->get_CurrentProcessId(&owner))&&belongs(DWORD(owner))&&
      SUCCEEDED(el->get_CurrentIsPassword(&pw))&&!pw &&
      SUCCEEDED(el->get_CurrentIsEnabled(&enabled))&&enabled&&
      SUCCEEDED(el->get_CurrentIsOffscreen(&off))&&!off;
  }
  bool canLegacyWrite(UI *el) const {
    auto legacy=pattern<IUIAutomationLegacyIAccessiblePattern>(el,UIA_LegacyIAccessiblePatternId);
    DWORD state=0;
    return legacy && SUCCEEDED(legacy->get_CurrentState(&state))&&nexora_visual::legacyEditable(state);
  }
  bool writeField(UI *el) {
    auto v=pattern<IUIAutomationValuePattern>(el,UIA_ValuePatternId);
    if(v){
      BOOL ro=TRUE;
      if(FAILED(v->get_CurrentIsReadOnly(&ro))||ro)return false;
      AutoString data;data.val=SysAllocString(arg.c_str());
      if(data.val&&currentEditor(el)&&SUCCEEDED(v->SetValue(data.val)))return true;
    }
    auto legacy=pattern<IUIAutomationLegacyIAccessiblePattern>(el,UIA_LegacyIAccessiblePatternId);
    DWORD state=0;
    return legacy && SUCCEEDED(legacy->get_CurrentState(&state))&&nexora_visual::legacyEditable(state)&&
           currentEditor(el)&&SUCCEEDED(legacy->SetValue(arg.c_str()));
  }
  // Focus-limited Unicode insertion is an explicit action for rich text
  // editors which expose no working SetValue. Never synthesize hotkeys,
  // Enter, a paste or a submission. Recheck the UIA identity on each chunk.
  bool insertText(UI *el) {
    if(arg.empty()||arg.size()>2048||!currentEditor(el))return false;
    for(wchar_t ch:arg)if(ch<32||ch==127)return false;
    if(FAILED(el->SetFocus()))return false;
    size_t off=0;
    while(off<arg.size()){
      ComPtr<UI> focus;
      BOOL same=FALSE;
      if(FAILED(u->GetFocusedElement(&focus))||!focus||
         FAILED(u->CompareElements(el,focus.Get(),&same))||!same||!currentEditor(focus.Get()))return false;
      for(int key:{VK_CONTROL,VK_MENU,VK_LWIN,VK_RWIN,VK_SHIFT})
        if(GetAsyncKeyState(key)&0x8000)return false;
      INPUT seq[96]{};
      unsigned n=0;
      do{
        wchar_t ch=arg[off++];
        for(DWORD flags:{DWORD(KEYEVENTF_UNICODE),DWORD(KEYEVENTF_UNICODE|KEYEVENTF_KEYUP)}){
          auto& key=seq[n++];key.type=INPUT_KEYBOARD;key.ki.wScan=ch;key.ki.dwFlags=flags;
        }
      }while(off<arg.size()&&(n<94||(arg[off-1]>=0xd800&&arg[off-1]<=0xdbff&&n<96)));
      if(cancelled()||GetForegroundWindow()!=w.h||SendInput(n,seq,sizeof(INPUT))!=n)return false;
    }
    return true;
  }

  void prepareCache() {
    if (FAILED(u->CreateCacheRequest(&cache)) || !cache) return;
    if (FAILED(cache->put_TreeScope(TreeScope_Element))) { cache.Reset(); return; }
    for (PROPERTYID id : {UIA_IsPasswordPropertyId, UIA_ControlTypePropertyId,
        UIA_ProcessIdPropertyId, UIA_IsOffscreenPropertyId, UIA_IsEnabledPropertyId,
        UIA_BoundingRectanglePropertyId, UIA_NativeWindowHandlePropertyId, UIA_AutomationIdPropertyId, UIA_AriaRolePropertyId, UIA_IsKeyboardFocusablePropertyId,
        UIA_IsValuePatternAvailablePropertyId, UIA_IsTextPatternAvailablePropertyId,
        UIA_IsInvokePatternAvailablePropertyId, UIA_IsTogglePatternAvailablePropertyId,
        UIA_IsExpandCollapsePatternAvailablePropertyId, UIA_IsSelectionItemPatternAvailablePropertyId,
        UIA_IsScrollPatternAvailablePropertyId}) {
      if (FAILED(cache->AddProperty(id))) { cache.Reset(); break; }
    }
  }
  bool has(UI *el, PROPERTYID id) const {
    // When this provider does not supply a cached flag, check the real pattern.
    if (!cache) return true;
    VARIANT v{}; HRESULT hr = el->GetCachedPropertyValueEx(id, TRUE, &v);
    bool maybe = FAILED(hr) || v.vt != VT_BOOL || v.boolVal != VARIANT_FALSE;
    VariantClear(&v);
    return maybe;
  }
  wstring rows, match, verb, arg;
  ULONGLONG until = GetTickCount64() + 1850;
  int count = 0;
  HANDLE cancel = nullptr;
  bool done = false, blocked = false, truncated = false, strict = false;
  explicit Tree(Win &target) : w(target) {}
  void element(UI *el, int depth, bool chrome=false) {
    if(cancelled()){blocked=true;return;}
    if (done || blocked)
      return;
    auto choice = nexora_visual::visit(strict, depth, count, rows.size(), GetTickCount64(), until);
    if (choice != nexora_visual::Visit::node) {
      if (choice == nexora_visual::Visit::stop) truncated = true; else partial = true;
      return;
    }
    BOOL pass = TRUE, hidden = TRUE, enabled = FALSE;
    CONTROLTYPEID type = 0;
    int pid = 0;
    auto unknown=[&](){if(strict)blocked=true;else partial=true;};
    if ((!cache || FAILED(el->get_CachedIsPassword(&pass))) && FAILED(el->get_CurrentIsPassword(&pass))) {unknown();return;}
    if(pass){if(strict){blocked=true;privateField=true;}return;}
    if (((!cache||FAILED(el->get_CachedControlType(&type)))&&FAILED(el->get_CurrentControlType(&type))) ||
        ((!cache||FAILED(el->get_CachedProcessId(&pid)))&&FAILED(el->get_CurrentProcessId(&pid))) ||
        !belongs(DWORD(pid))) {unknown();return;}
    if((!cache||FAILED(el->get_CachedIsOffscreen(&hidden)))&&FAILED(el->get_CurrentIsOffscreen(&hidden))){unknown();return;}
    const bool doc=type==UIA_DocumentControlTypeId, custom=type==UIA_CustomControlTypeId;
    const bool group=type==UIA_GroupControlTypeId || type==UIA_PaneControlTypeId;
    const bool combo=type==UIA_ComboBoxControlTypeId;
    chrome=chrome || type==UIA_TitleBarControlTypeId;
    bool input=type==UIA_EditControlTypeId;
    AutoString aid;
    HRESULT aidHr=cache?el->get_CachedAutomationId(&aid.val):el->get_CurrentAutomationId(&aid.val);
    if(FAILED(aidHr)&&cache)aidHr=el->get_CurrentAutomationId(&aid.val);
    if(FAILED(aidHr)&&strict){unknown();return;}
    if(sensitive(aid.get())){if(strict){blocked=true;privateField=true;}return;}
    AutoString aria;
    if(cache)el->get_CachedAriaRole(&aria.val);else el->get_CurrentAriaRole(&aria.val);
    wstring role=lower(aria.get());
    if(doc||role==L"document")sawDocument=true;
    BOOL keyboard=FALSE;
    if(!strict){
      if(cache)el->get_CachedIsKeyboardFocusable(&keyboard);else el->get_CurrentIsKeyboardFocusable(&keyboard);
      bool writable=false,hasValue=false,hasText=false;
      if((doc||custom)&&has(el,UIA_IsValuePatternAvailablePropertyId)){
        auto value=pattern<IUIAutomationValuePattern>(el,UIA_ValuePatternId);
        BOOL ro=TRUE;
        hasValue=bool(value);
        writable=value && SUCCEEDED(value->get_CurrentIsReadOnly(&ro))&&!ro;
      }
      if(custom&&has(el,UIA_IsTextPatternAvailablePropertyId))
        hasText=bool(pattern<IUIAutomationTextPattern>(el,UIA_TextPatternId));
      input=nexora_visual::editor(input,doc,custom,hasValue,hasText,writable,role);
    }else{
      // Do not request text/value or accessible names of editable controls.
      if(!input&&!combo&&!custom&&!doc&&!nexora_visual::editRole(role)&&
         type!=UIA_TextControlTypeId&&!hidden){
        AutoString caption;
        if(FAILED(el->get_CurrentName(&caption.val))){unknown();return;}
        if(sensitive(caption.get())){blocked=true;privateField=true;return;}
      }
    }
    // A provider can mark a web surface offscreen while exposing visible
    // controls beneath it. Do not dispatch actions to the hidden parent.
    if (!strict && depth>0 && !hidden && !chrome) {
      wstring kind, actions, label;
      switch (type) {
      case UIA_SplitButtonControlTypeId:
      case UIA_ButtonControlTypeId:
        kind = L"button";
        break;
      case UIA_HyperlinkControlTypeId:
        kind = L"link";
        break;
      case UIA_MenuItemControlTypeId:
        kind = L"menu";
        break;
      case UIA_TabItemControlTypeId:
        kind = L"tabitem";
        break;
      case UIA_EditControlTypeId:
        kind = L"edit";
        break;
      case UIA_ComboBoxControlTypeId:
        kind = L"menu";
        break;
      case UIA_CheckBoxControlTypeId:
      case UIA_RadioButtonControlTypeId:
        kind = L"toggle";
        break;
      case UIA_TreeItemControlTypeId:
      case UIA_ListItemControlTypeId:
      case UIA_DataItemControlTypeId:
        kind = L"option";
        break;
      case UIA_DataGridControlTypeId:
      case UIA_TableControlTypeId:
      case UIA_TabControlTypeId:
      case UIA_MenuBarControlTypeId:
      case UIA_MenuControlTypeId:
      case UIA_ToolBarControlTypeId:
      case UIA_GroupControlTypeId:
      case UIA_HeaderControlTypeId:
      case UIA_ListControlTypeId:
      case UIA_TreeControlTypeId:
      case UIA_DocumentControlTypeId:
      case UIA_PaneControlTypeId:
        kind = L"list";
        break;
      case UIA_CustomControlTypeId:
        kind = L"control";
        break;
      case UIA_HeaderItemControlTypeId:
        kind = L"button";
        break;
      case UIA_ProgressBarControlTypeId:
      case UIA_StatusBarControlTypeId:
      case UIA_ImageControlTypeId:
      case UIA_TextControlTypeId:
        kind = L"label";
        break;
      }
      if(input&&!combo)kind=L"edit";
      else if(nexora_visual::controlRole(role)&&(kind.empty()||kind==L"control"||kind==L"list"))
        kind=role==L"link"?L"link":role==L"tab"?L"tabitem":role==L"option"?L"option":L"button";
      if (!kind.empty()) {
        if (!input && !combo && !doc) {
          AutoString name;
          if (SUCCEEDED(el->get_CurrentName(&name.val)))
            label = clean(name.get());
          if(label.empty()&&(kind==L"button"||kind==L"menu"||kind==L"link")){
            AutoString tip;
            if(SUCCEEDED(el->get_CurrentHelpText(&tip.val)))label=clean(tip.get());
          }
          if (sensitive(label))
            return;
        }
        wstring key = reference(el, type, label + aid.get());
        BOOL checked = FALSE;
        bool actionable = !key.empty();
        if (!actionable && match.empty() && !label.empty())
          key = L"display." + to_wstring(count); // never an action ID
        if (!key.empty() && (match.empty() || (actionable && key == match))) {
          if (cache) el->get_CachedIsEnabled(&enabled); else el->get_CurrentIsEnabled(&enabled);
          auto add = [&](const wchar_t *op) {
            if (!actions.empty())
              actions += L" ";
            actions += op;
          };
          if (!actionable) {
            // Read-only label from a provider without a runtime ID.
          } else if (kind == L"edit") {
            BOOL ro = TRUE;
            auto v = pattern<IUIAutomationValuePattern>(el, UIA_ValuePatternId);
            bool writable=v&&SUCCEEDED(v->get_CurrentIsReadOnly(&ro))&&!ro;
            if(writable||(!v&&canLegacyWrite(el)))add(L"write");
            if(keyboard && (!v||writable) && (type==UIA_EditControlTypeId||nexora_visual::editRole(role)))
              add(L"insert");
          } else {
            if (kind != L"list" && kind != L"label") {
              if (has(el, UIA_IsInvokePatternAvailablePropertyId) && pattern<IUIAutomationInvokePattern>(el, UIA_InvokePatternId))
                add(L"press");
              if (has(el, UIA_IsTogglePatternAvailablePropertyId)) if (auto t = pattern<IUIAutomationTogglePattern>(el, UIA_TogglePatternId)) {
                ToggleState state{};
                if (SUCCEEDED(t->get_CurrentToggleState(&state)))
                  checked = state == ToggleState_On;
                add(L"toggle");
              }
              if (has(el, UIA_IsSelectionItemPatternAvailablePropertyId)) if (auto sel = pattern<IUIAutomationSelectionItemPattern>(el, UIA_SelectionItemPatternId)) {
                sel->get_CurrentIsSelected(&checked);
                add(L"select");
              }
              if (has(el, UIA_IsExpandCollapsePatternAvailablePropertyId) && pattern<IUIAutomationExpandCollapsePattern>(el, UIA_ExpandCollapsePatternId)) {
                add(L"expand");
                add(L"collapse");
              }
            }
            // Some Chromium links and menu buttons only implement MSAA.
            if(actions.empty() && (kind==L"button"||kind==L"menu"||kind==L"link"||kind==L"option"||kind==L"tabitem")){
              auto alt=pattern<IUIAutomationLegacyIAccessiblePattern>(el,UIA_LegacyIAccessiblePatternId);
              AutoString def;
              if(alt&&SUCCEEDED(alt->get_CurrentDefaultAction(&def.val))&&!def.get().empty())add(L"press");
            }
            if (kind == L"list" && has(el, UIA_IsScrollPatternAvailablePropertyId)) {
              BOOL vertical = FALSE;
              auto scroll = pattern<IUIAutomationScrollPattern>(el, UIA_ScrollPatternId);
              if (scroll && SUCCEEDED(scroll->get_CurrentVerticallyScrollable(&vertical)) && vertical) {
                add(L"up");
                add(L"down");
              }
            }
          }
          if (match.empty()) {
            if(!actions.empty()&&kind!=L"list")++useful;
            if (!actions.empty() || !label.empty() || kind == L"edit")
              rows += key + L"\t" + kind + L"\t" + label + L"\t" + actions + L"\t" + (enabled ? L"1" : L"0") +
                      L"\t" + (checked ? L"1" : L"0") + L"\t" + (actions.empty()?L"":normalizedBox(el)) + L"\n";
          } else if (enabled && (!cancel || WaitForSingleObject(cancel, 0) == WAIT_TIMEOUT) &&
                     w.foreground() && SUCCEEDED(el->get_CurrentIsPassword(&pass)) && !pass) {
            if ((L" "+actions+L" ").find(L" "+verb+L" ")==wstring::npos || !currentEditor(el))return;
            if (verb == L"press") {
              auto v = pattern<IUIAutomationInvokePattern>(el, UIA_InvokePatternId);
              if(v)done=SUCCEEDED(v->Invoke());
              else {
                auto legacy=pattern<IUIAutomationLegacyIAccessiblePattern>(el,UIA_LegacyIAccessiblePatternId);
                done=legacy&&currentEditor(el)&&SUCCEEDED(legacy->DoDefaultAction());
              }
            }
            if (verb == L"toggle") {
              auto v = pattern<IUIAutomationTogglePattern>(el, UIA_TogglePatternId);
              done = v && SUCCEEDED(v->Toggle());
            }
            if (verb == L"select") {
              auto v = pattern<IUIAutomationSelectionItemPattern>(el, UIA_SelectionItemPatternId);
              done = v && SUCCEEDED(v->Select());
            }
            if (verb == L"expand" || verb == L"collapse") {
              auto v = pattern<IUIAutomationExpandCollapsePattern>(el, UIA_ExpandCollapsePatternId);
              done = v && SUCCEEDED(verb == L"expand" ? v->Expand() : v->Collapse());
            }
            if (verb == L"up" || verb == L"down") {
              auto v = pattern<IUIAutomationScrollPattern>(el, UIA_ScrollPatternId);
              done = v &&
                     SUCCEEDED(v->Scroll(ScrollAmount_NoAmount, verb == L"up" ? ScrollAmount_LargeDecrement
                                                                              : ScrollAmount_LargeIncrement));
            }
            if (verb == L"write" && kind == L"edit")done=writeField(el);
            if (verb == L"insert" && kind == L"edit")done=insertText(el);
            return;
          }
        }
      }
    }
    // Only actual editors have private text descendants. Read-only documents
    // often contain the entire application, including menus and the composer.
    if (!strict && ((input && !combo)||chrome))return;
    if (!strict && hidden && !doc && !combo && !custom && !group && depth>0 &&
        type!=UIA_WindowControlTypeId && type!=UIA_ListControlTypeId && type!=UIA_TreeControlTypeId)return;
    if(cache&&raw){
      ComPtr<IUIAutomationElementArray> children;
      if(SUCCEEDED(el->FindAllBuildCache(TreeScope_Children,raw.Get(),cache.Get(),&children))&&children){
        int n=0;
        if(SUCCEEDED(children->get_Length(&n))){
          if(n>0)rememberHost(el);
          for(int i=0;i<n&&!done&&!blocked&&!truncated;++i){
            ComPtr<UI> ch;
            if(FAILED(children->GetElement(i,&ch))||!ch){unknown();continue;}
            element(ch.Get(),depth+1,chrome);
          }
          return;
        }
      }
    }
    ComPtr<UI> child;
    HRESULT hr = cache ? walker->GetFirstChildElementBuildCache(el, cache.Get(), &child)
                       : walker->GetFirstChildElement(el, &child);
    if (FAILED(hr) && !strict) partial = true;
    if (FAILED(hr) && strict)
      blocked = true;
    while (child && !done && !blocked && !truncated) {
      element(child.Get(), depth + 1,chrome);
      if (done || blocked || truncated)
        return;
      ComPtr<UI> next;
      HRESULT nextHr = cache ? walker->GetNextSiblingElementBuildCache(child.Get(), cache.Get(), &next)
                             : walker->GetNextSiblingElement(child.Get(), &next);
      if (FAILED(nextHr)) {
        if (strict) blocked = true; else partial = true;
      }
      child = std::move(next);
    }
  }
  bool scan() {
    nxwgc::DpiScope dpi;
    if(!strict&&GetClientRect(w.h,&client)){
      POINT origin{};
      if(ClientToScreen(w.h,&origin))OffsetRect(&client,origin.x,origin.y);
      else client={};
    }
    if (w.browser() || w.exe == L"explorer.exe" || !w.current() || IsIconic(w.h))
      return false;
    if (FAILED(CoCreateInstance(__uuidof(CUIAutomation8), nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&u))) &&
        FAILED(CoCreateInstance(__uuidof(CUIAutomation), nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&u))))
      return false;
    ComPtr<IUIAutomation2> tuning;
    if (SUCCEEDED(u.As(&tuning))) {
      tuning->put_ConnectionTimeout(600);
      tuning->put_TransactionTimeout(600);
    }
    ComPtr<UI> root;
    if(FAILED(u->get_RawViewWalker(&walker))||!walker)return false;
    u->get_RawViewCondition(&raw);
    EnumChildWindows(w.h,collect,reinterpret_cast<LPARAM>(this));
    prepareCache();
    if(cache&&raw)cache->put_TreeFilter(raw.Get());
    if (cache && FAILED(u->ElementFromHandleBuildCache(w.h, cache.Get(), &root))) cache.Reset();
    if (!root && (FAILED(u->ElementFromHandle(w.h, &root)) || !root)) return false;
    until=GetTickCount64()+(strict?2100:2850);
    element(root.Get(),0);
    // Some Electron and WebView2 apps expose only a frame on the first
    // parent query. Ask the actual client HWND, never the desktop root.
    if(!blocked&&!truncated&&!done&&(strict||!sawDocument||useful<2||!match.empty())){
      for(auto h:hosts){
        if(done||blocked||truncated||cancelled())break;
        if(find(scannedHosts.begin(),scannedHosts.end(),h.first)!=scannedHosts.end())continue;
        DWORD pid=0;
        if(!IsWindowVisible(h.first)||GetAncestor(h.first,GA_ROOT)!=w.h||
           !GetWindowThreadProcessId(h.first,&pid)||pid!=h.second)continue;
        wchar_t cls[160]{};GetClassNameW(h.first,cls,160);
        if(strict&&wcscmp(cls,L"Chrome_RenderWidgetHostHWND"))continue;
        ComPtr<UI> nested;
        HRESULT hr=cache?u->ElementFromHandleBuildCache(h.first,cache.Get(),&nested):u->ElementFromHandle(h.first,&nested);
        if(FAILED(hr)||!nested){if(strict)blocked=true;else partial=true;continue;}
        BOOL same=FALSE;
        if(SUCCEEDED(u->CompareElements(root.Get(),nested.Get(),&same))&&same)continue;
        element(nested.Get(),1);
      }
    }
    return !cancelled()&&!blocked && (!strict || !truncated) && w.current();
  }
};

// Ask the shell for an icon (never a document thumbnail) at the phone's
// requested physical size. Do not upscale small source artwork.
int shellIcon(PCWSTR path, int requested, BYTE *out, int cap) {
  int edge = clamp(requested > 0 ? requested : 96, 40, 160);
  ComPtr<IShellItemImageFactory> item;
  HBITMAP image = nullptr;
  if (FAILED(SHCreateItemFromParsingName(path, nullptr, IID_PPV_ARGS(&item))) ||
      FAILED(item->GetImage(SIZE{edge, edge}, SIIGBF_ICONONLY, &image)) || !image)
    return 0; // keep the crisp Android vector placeholder; never upscale a small shell image
  BITMAP meta{}; int size = 0;
  if (GetObjectW(image, sizeof(meta), &meta) && meta.bmWidth > 0 && meta.bmHeight > 0 &&
      meta.bmWidth <= edge && meta.bmHeight <= edge && 8 + meta.bmWidth * meta.bmHeight * 4 <= cap) {
    BITMAPINFO info{}; auto &bi = info.bmiHeader;
    bi.biSize = sizeof(bi); bi.biWidth = meta.bmWidth; bi.biHeight = -meta.bmHeight;
    bi.biPlanes = 1; bi.biBitCount = 32; bi.biCompression = BI_RGB;
    HDC dc = CreateCompatibleDC(nullptr);
    if (dc && GetDIBits(dc, image, 0, meta.bmHeight, out + 8, &info, DIB_RGB_COLORS) == meta.bmHeight) {
      memcpy(out, &meta.bmWidth, 4); memcpy(out + 4, &meta.bmHeight, 4);
      size = 8 + meta.bmWidth * meta.bmHeight * 4;
    }
    if (dc) DeleteDC(dc);
  }
  DeleteObject(image);
  return size;
}
int result(const wstring &data, BYTE *out, int cap) {
  if (data.empty())
    return 1;
  int n = WideCharToMultiByte(CP_UTF8, WC_ERR_INVALID_CHARS, data.data(), (int)data.size(), (char *)out, cap,
                              nullptr, nullptr);
  return n ? n : 0;
}
char frameGuard(Win &w, HANDLE revoke) {
  // Browser and Explorer have separate adapters and may contain private
  // profiles or credentials. Regular apps must still pass the full screen
  // policy; no executable names supplied by the phone are trusted.
  if (!revoke || WaitForSingleObject(revoke,0)!=WAIT_TIMEOUT || !normal() || !w.current() ||
      w.browser() || w.exe==L"explorer.exe") return 'P';
  if (!w.foreground() || IsHungAppWindow(w.h)) return 'F';
  DWORD affinity=0;
  if(GetWindowDisplayAffinity(w.h,&affinity)&&affinity!=WDA_NONE) return 'P';
  Tree t(w); t.strict=true; t.cancel=revoke;
  if(!t.scan())return t.privateField?'D':t.truncated?'L':'A';
  return w.foreground()?0:'F';
}

} // namespace

#include "photo.h"
extern "C" __declspec(dllexport) int NX_Remote(PCWSTR op, HWND h, PCWSTR stamp, PCWSTR id, PCWSTR value,
                                               BYTE *out, int cap, int x, int y, HANDLE revoke) {
  try {
    wstring verb(op);
    if(verb==L"releaseLeft"){INPUT up{};up.type=INPUT_MOUSE;up.mi.dwFlags=MOUSEEVENTF_LEFTUP;return SendInput(1,&up,sizeof(up))==1;}
    if(verb==L"endframe") {
      // Cleanup must work after revocation, on the lock screen and when the
      // target no longer exists. Match internal stream ownership before close.
      nxwgc::stop(revoke,h,id,stamp);
      return 1;
    }
    auto active = [&] { return (!revoke || WaitForSingleObject(revoke, 0) == WAIT_TIMEOUT) && normal(); };
    if (!active())
      return verb==L"frame"?nxwgc::reason(out,cap,'P'):0;
    if (verb == L"safe")
      return ordinary(GetCurrentProcess());
    Apartment apt;
    if (FAILED(apt.hr))
      return 0;
    if(verb==L"dragMove"||verb==L"pressLeft"||verb==L"move"||verb==L"cursor"||verb==L"screen"||verb==L"type"||verb==L"enter"||verb==L"erase"||verb==L"click"||verb==L"right"||verb==L"wheelUp"||verb==L"wheelDown")return desktop(verb,value,x,y,out,cap,revoke);
    if (verb == L"home") {
      wstring rows;
      EnumWindows(enumerate, reinterpret_cast<LPARAM>(&rows));
      return result(rows, out, cap);
    }
    if (verb == L"icon")
      return shellIcon(value, x, out, cap);
    if (verb == L"verifyChrome")
      return value && *value && ordinary(GetCurrentProcess()) && nxChromeSigned(value) && active();
    if (verb == L"shortcutTarget") {
      // Read only: never invoke the shortcut or resolve with search/tracking.
      if (!value || !*value || !ordinary(GetCurrentProcess()))
        return 0;
      ComPtr<IShellLinkW> link;
      ComPtr<IPersistFile> file;
      wchar_t path[32768] = {}, args[32768] = {};
      if (FAILED(CoCreateInstance(CLSID_ShellLink, nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&link))) ||
          FAILED(link.As(&file)) || FAILED(file->Load(value, STGM_READ)) ||
          link->GetPath(path, 32768, nullptr, SLGP_RAWPATH) != S_OK || !*path ||
          FAILED(link->GetArguments(args, 32768)) || !active())
        return 0;
      // Chrome pins often include --profile-directory or an app ID. No
      // shortcut argument, verb, working directory or URL is ever forwarded.
      wchar_t expanded[32768]{};
      DWORD length=ExpandEnvironmentStringsW(path,expanded,32768);
      if(!length||length>32768)return 0;
      return result((*args ? wstring(L"args:") : wstring()) + expanded, out, cap);
    }

    if (verb == L"open") {
      SHELLEXECUTEINFOW info = {};
      info.cbSize = sizeof(info);
      info.fMask = SEE_MASK_FLAG_NO_UI | SEE_MASK_NOASYNC;
      info.lpVerb = L"open";
      info.lpFile = value;
      info.nShow = SW_SHOWNORMAL;
      return active() && ShellExecuteExW(&info);
    }
    int media = verb == L"play"   ? APPCOMMAND_MEDIA_PLAY_PAUSE
                : verb == L"next" ? APPCOMMAND_MEDIA_NEXTTRACK
                : verb == L"prev" ? APPCOMMAND_MEDIA_PREVIOUSTRACK
                : verb == L"vol+" ? APPCOMMAND_VOLUME_UP
                : verb == L"vol-" ? APPCOMMAND_VOLUME_DOWN
                : verb == L"mute" ? APPCOMMAND_VOLUME_MUTE
                                  : 0;
    if (media) {
      HWND shell = GetShellWindow();
      return shell && PostMessageW(shell, WM_APPCOMMAND, (WPARAM)shell, MAKELPARAM(0, media));
    }
    Win w(h);
    if (!w.check() || w.stamp != stamp || !active())
      return verb==L"frame"?nxwgc::reason(out,cap,IsWindow(h)?'P':'F'):0;
    if (verb == L"exists")
      return 1;
    if (verb == L"min" || verb == L"max" || verb == L"restore") {
      ShowWindowAsync(h, verb == L"min" ? SW_MINIMIZE : verb == L"max" ? SW_MAXIMIZE : SW_RESTORE);
      return 1;
    }
    if (verb == L"focus") {
      if (!IsWindowEnabled(h) || IsHungAppWindow(h))
        return 0;
      if (IsIconic(h)) {
        ShowWindowAsync(h, SW_RESTORE);
        for (int i = 0; i < 15 && IsIconic(h); ++i)
          Sleep(20);
      }
      if (!active() || !w.current() || IsIconic(h))
        return 0;
      if (GetForegroundWindow() != h)
        SetForegroundWindow(h);
      // Ask the accessibility provider to focus its own window if available.
      // No synthetic keypresses, thread attachment or privilege escalation.
      if (GetForegroundWindow() != h) {
        ComPtr<IUIAutomation> u;
        ComPtr<UI> root;
        if (SUCCEEDED(
                CoCreateInstance(__uuidof(CUIAutomation), nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&u))) &&
            SUCCEEDED(u->ElementFromHandle(h, &root)) && root && active() && w.current())
          root->SetFocus();
      }
      for (int i = 0; i < 10 && GetForegroundWindow() != h; ++i)
        Sleep(15);
      if (active() && w.foreground())
        return 1;
      FlashWindow(h, TRUE);
      return 0;
    }
    if (verb == L"close")
      return PostMessageW(h, WM_CLOSE, 0, 0);
    if (verb == L"frame") {
      if(char why=frameGuard(w,revoke)) { nxwgc::stop(revoke,h,id,stamp); return nxwgc::reason(out,cap,why); }
      int size=nxwgc::frame(revoke,h,id,stamp,out,cap);
      if(!active() || !w.current()) { nxwgc::stop(revoke,h,id,stamp); return 0; }
      if(size>1) if(char why=frameGuard(w,revoke)) { nxwgc::stop(revoke,h,id,stamp); return nxwgc::reason(out,cap,why); }
      return size;
    }
    if (verb == L"tap") {
      // Expanding view-only window coverage must not also silently expand
      // the original coordinate-input permission (UIA actions remain separate).
      if (w.exe != L"vlc.exe" && w.exe != L"mpv.exe" && w.exe != L"mspaint.exe" && w.exe != L"wmplayer.exe" &&
          w.exe != L"mpc-hc64.exe" && w.exe != L"calculatorapp.exe" && w.exe != L"calc.exe")
        return 0;
      RECT rc = {};
      if (x < 0 || y < 0 || x >= 10000 || y >= 10000 || frameGuard(w,revoke) || !GetClientRect(h, &rc) || !active())
        return 0;
      POINT pt{x * rc.right / 10000, y * rc.bottom / 10000};
      HWND dest = ChildWindowFromPointEx(h, pt, CWP_SKIPINVISIBLE | CWP_SKIPDISABLED | CWP_SKIPTRANSPARENT);
      DWORD pid = 0;
      if (!dest || !GetWindowThreadProcessId(dest, &pid) || pid != w.pid || GetAncestor(dest, GA_ROOT) != h)
        return 0;
      MapWindowPoints(h, dest, &pt, 1);
      LPARAM where = MAKELPARAM(pt.x, pt.y);
      return w.foreground() && PostMessageW(dest, WM_LBUTTONDOWN, MK_LBUTTON, where) &&
             PostMessageW(dest, WM_LBUTTONUP, 0, where);
    }
    Tree tree(w);
    tree.match = id;
    tree.verb = verb;
    tree.arg = value;
    tree.cancel=revoke;
    if (verb == L"inspect") {
      if (!tree.scan()) return 0;
      if (tree.partial || tree.truncated) tree.rows += L"!partial\n";
      return result(tree.rows, out, cap);
    }
    if (tree.match.empty() || !w.foreground())
      return 0;
    tree.cancel = revoke;
    return tree.scan() && tree.done;
  } catch (...) {
    return 0;
  }
}
