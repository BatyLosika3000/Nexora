package local.phonebridge;

// A VPN may report several transports. Always protect an existing Wi-Fi uplink.
final class Uplink {
 static String check(boolean validated, boolean vpn, boolean wifi, boolean cell,
                     boolean radioOn, boolean concurrent) {
  if(!validated)return "unvalidated";
  if(!radioOn)return "wifiOff";
  if(wifi)return concurrent?"":"single";
  if(cell)return "";
  return vpn?"vpnUnknown":"unknown";
 }
}
