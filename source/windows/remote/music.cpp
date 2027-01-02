#include <winrt/Windows.Foundation.h>
#include <winrt/Windows.Media.Control.h>
#include <windows.h>
#include <string>
using namespace winrt;
using namespace Windows::Media::Control;
extern "C" __declspec(dllexport) int NX_RemoteMusic(PCWSTR verb, PWSTR out, unsigned size) {
  try {
    init_apartment(apartment_type::multi_threaded);
    struct Close {
      ~Close() { uninit_apartment(); }
    } cleanup;
    auto mgr = GlobalSystemMediaTransportControlsSessionManager::RequestAsync().get();
    auto session = mgr.GetCurrentSession();
    if (!session)
      return 0;
    std::wstring op(verb);
    if (op == L"play")
      return session.TryTogglePlayPauseAsync().get();
    if (op == L"prev")
      return session.TrySkipPreviousAsync().get();
    if (op == L"next")
      return session.TrySkipNextAsync().get();
    if (op != L"now")
      return 0;
    auto props = session.TryGetMediaPropertiesAsync().get();
    std::wstring label(props.Title());
    if (!props.Artist().empty())
      label += std::wstring(L" · ") + std::wstring(props.Artist());
    if (!label.empty() && label.size() < size)
      return wcscpy_s(out, size, label.c_str()) == 0;
  } catch (...) {
  }
  return 0;
}
