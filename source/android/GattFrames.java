package local.phonebridge;

import java.io.*;

// One bounded, ordered GATT message per challenge or encrypted control frame.
final class GattFrames {
 private int seq;
 private final ByteArrayOutputStream body=new ByteArrayOutputStream();
 static int payload(int mtu){return Math.max(18,Math.min(180,mtu-5));}
 static byte[] part(byte[] value,int offset,int size,int seq){
  int count=Math.min(size,value.length-offset);
  byte[] out=new byte[count+2];
  out[0]=(byte)((seq>>8)|(offset+count==value.length?128:0));out[1]=(byte)seq;
  System.arraycopy(value,offset,out,2,count);return out;
 }
 byte[] accept(byte[] p)throws IOException{
  if(p==null||p.length<3||p.length>512||((p[0]&127)*256+(p[1]&255))!=seq||body.size()+p.length-2>32772)throw new IOException("GATT fragments");
  body.write(p,2,p.length-2);seq++;
  if((p[0]&128)==0)return null;
  byte[] bytes=body.toByteArray();body.reset();seq=0;return bytes;
 }
}
