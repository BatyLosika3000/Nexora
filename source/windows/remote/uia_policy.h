#pragma once
#include <string_view>

namespace nexora_visual {
// A web document is a container. A single editor masquerading as a document
// owns its text nodes and those nodes must never become remote labels.
inline bool editRole(std::wstring_view role) {
  return role == L"textbox" || role == L"searchbox" || role == L"combobox";
}
inline bool controlRole(std::wstring_view role) {
  return role==L"button" || role==L"link" || role==L"menuitem" ||
         role==L"menuitemradio" || role==L"menuitemcheckbox" ||
         role==L"tab" || role==L"option" || role==L"switch";
}
inline bool editor(bool nativeEdit,bool document,bool custom,
                   bool value,bool text,bool writable,std::wstring_view role) {
  return nativeEdit || editRole(role) || (document && writable) ||
         (custom && (value || (text && !controlRole(role) && role!=L"document" &&
                               role!=L"group" && role!=L"region" && role!=L"main")));
}
inline bool legacyEditable(unsigned long state) {
  // STATE_SYSTEM_UNAVAILABLE, READONLY and PROTECTED.
  return (state & (0x1UL|0x40UL|0x20000000UL)) == 0;
}
}
