import java.io.*;
import java.net.*;
import java.security.*;
import java.security.cert.X509Certificate;
import java.util.*;
import javax.net.ssl.*;
public class WifiProbe {
 public static void main(String[] args)throws Exception {
  BufferedReader r=new BufferedReader(new InputStreamReader(System.in));
  String pin=r.readLine(),token=r.readLine(),sha=r.readLine();int port=Integer.parseInt(r.readLine());int size=Integer.parseInt(r.readLine());
  SSLContext ssl=SSLContext.getInstance("TLS");
  ssl.init(null,new TrustManager[]{new X509TrustManager(){
   public void checkClientTrusted(X509Certificate[] x,String a)throws java.security.cert.CertificateException{throw new java.security.cert.CertificateException();}
   public void checkServerTrusted(X509Certificate[] x,String a)throws java.security.cert.CertificateException{try{if(!pin.equals(HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(x[0].getPublicKey().getEncoded()))))throw new Exception();x[0].checkValidity();}catch(Exception e){throw new java.security.cert.CertificateException(e);}}
   public X509Certificate[] getAcceptedIssuers(){return new X509Certificate[0];}
  }},new SecureRandom());
  try(Socket raw=new Socket("127.0.0.1",port);SSLSocket socket=(SSLSocket)ssl.getSocketFactory().createSocket(raw,"127.0.0.1",port,true)){
   socket.setSoTimeout(5000);socket.setUseClientMode(true);socket.setEnabledProtocols(new String[]{"TLSv1.3"});socket.startHandshake();
   socket.getOutputStream().write(token.getBytes("US-ASCII"));socket.getOutputStream().flush();
   byte[] data=socket.getInputStream().readAllBytes();
   if(data.length!=size||!sha.equals(HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(data))))throw new IOException("integrity");
   System.out.println(socket.getSession().getProtocol()+" "+data.length+" SHA256 OK");
  }
 }
}
