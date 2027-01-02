#pragma once
#include <wintrust.h>
#include <softpub.h>
#include <wincrypt.h>

// A user-level Chrome install is outside the protected Program Files trees.
// Only the fixed known-folder path can reach this check from the Go adapter.
inline bool nxChromeSigned(PCWSTR path) {
  WINTRUST_FILE_INFO file{};
  file.cbStruct=sizeof(file);
  file.pcwszFilePath=path;
  GUID policy=WINTRUST_ACTION_GENERIC_VERIFY_V2;
  WINTRUST_DATA data{};
  data.cbStruct=sizeof(data);
  data.dwUIChoice=WTD_UI_NONE;
  data.fdwRevocationChecks=WTD_REVOKE_NONE;
  data.dwUnionChoice=WTD_CHOICE_FILE;
  data.pFile=&file;
  data.dwStateAction=WTD_STATEACTION_VERIFY;
  data.dwProvFlags=WTD_CACHE_ONLY_URL_RETRIEVAL;
  LONG rc=WinVerifyTrust(reinterpret_cast<HWND>(INVALID_HANDLE_VALUE),&policy,&data);
  bool ok=false;
  if (rc==ERROR_SUCCESS && data.hWVTStateData) {
    auto prov=WTHelperProvDataFromStateData(data.hWVTStateData);
    auto signer=prov?WTHelperGetProvSignerFromChain(prov,0,FALSE,0):nullptr;
    auto leaf=signer?WTHelperGetProvCertFromChain(signer,0):nullptr;
    if(leaf&&leaf->pCert){
      wchar_t org[160]{};
      DWORD n=CertGetNameStringW(leaf->pCert,CERT_NAME_ATTR_TYPE,0,
              const_cast<char*>(szOID_ORGANIZATION_NAME),org,160);
      ok=n>1&&n<160&&(!wcscmp(org,L"Google LLC")||!wcscmp(org,L"Google Inc"));
    }
  }
  data.dwStateAction=WTD_STATEACTION_CLOSE;
  WinVerifyTrust(reinterpret_cast<HWND>(INVALID_HANDLE_VALUE),&policy,&data);
  return ok;
}
