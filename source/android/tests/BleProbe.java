package local.phonebridge;
import java.io.*;
import java.util.*;
import java.security.*;
import javax.crypto.spec.SecretKeySpec;

public final class BleProbe {
 static int mtu;
 static final DataInputStream raw=new DataInputStream(System.in);
 static final DataOutputStream tx=new DataOutputStream(System.out);
 static final DataInputStream input=new DataInputStream(new InputStream(){
   final GattFrames rx=new GattFrames();
   byte[] b=new byte[0];int off;
   public int read()throws IOException{
     if(off==b.length){
       do{byte[] p=new byte[raw.readUnsignedShort()];raw.readFully(p);b=rx.accept(p);}while(b==null);
       off=0;
     }
     return b[off++]&255;
   }
 });
 static final DataOutputStream output=new DataOutputStream(new OutputStream(){
   public void write(int v)throws IOException{throw new IOException();}
   public void write(byte[] b,int at,int len)throws IOException{
    int step=GattFrames.payload(mtu);
    for(int i=0,seq=0;i<len;i+=step,seq++){
     byte[] p=GattFrames.part(b,i,step,seq);
     tx.writeShort(p.length);tx.write(p);
    }
    tx.flush();
   }
 });
 public static void main(String[] args)throws Exception{
  SecretKeySpec k=new SecretKeySpec(Base64.getUrlDecoder().decode(args[0]),"AES");SecureRandom r=new SecureRandom();
  mtu=Integer.parseInt(args[1]);
  String note="{\"ID\":\"00000000-0000-0000-0000-000000000001\",\"App\":\"Example\",\"Body\":\"Привет 📱\",\"Reply\":true}";
  String beacon="{\"Radio\":{\"EventRadio\":true,\"Battery\":72,\"Charging\":true,\"Locked\":true,\"Session\":\"demo\",\"Eco\":true,\"Proximity\":true,\"WakeLinked\":true,\"WakeTicket\":\"AAAAAAAAAAAAAAAAAAAAAA==\"}}";
  String[] requests={beacon,note,note,beacon};
  for(String q:requests){
   String reply=new String(ControlFrame.exchange(k,r,q.getBytes("UTF-8"),input,output),"UTF-8");
   if(!reply.contains(q==note?"\"Status\":\"ok\"":"\"Eco\":\"1\""))throw new AssertionError(reply);
  }
  input.readFully(new byte[32]);
 }
}
