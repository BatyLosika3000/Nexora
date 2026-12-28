package local.phonebridge;
import java.net.*;
final class PeerRoute {
 static boolean matches(InetAddress local, InetAddress host, int bits){
  if(!(local instanceof Inet4Address)||!(host instanceof Inet4Address)
     ||!local.isSiteLocalAddress()||!host.isSiteLocalAddress()
     ||local.equals(host)||bits<1||bits>31)return false;
  byte[] a=local.getAddress(),b=host.getAddress();
  for(int i=0;i<bits;i++)if(((a[i/8]^b[i/8])&(128>>(i%8)))!=0)return false;
  return true;
 }
}
