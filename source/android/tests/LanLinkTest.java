package local.phonebridge;
public final class LanLinkTest {
 public static void main(String[] args)throws Exception{
  for(String ip:new String[]{"192.168.0.1","10.0.0.1","172.31.5.8"})if(!LanLink.privateIP(ip))throw new AssertionError(ip);
  for(String ip:new String[]{"127.0.0.1","8.8.8.8","169.254.1.1","192.168.1.999","localhost","172.32.0.1","::1"})if(LanLink.privateIP(ip))throw new AssertionError(ip);
  byte[] key=new byte[32],nonce=new byte[16];byte[] result=LanLink.mac(key,"Nexora reverse discovery v1 request",nonce,null);
  StringBuilder hex=new StringBuilder();for(byte b:result)hex.append(String.format("%02x",b&255));
  if(!hex.toString().equals("93a310e4902e5a3514f6549932973406128c07f18ec7a807ef0c47bafabcf7f3"))throw new AssertionError(hex.toString());
  System.out.println("LAN private address and discovery MAC OK");
 }
}
