package local.phonebridge;
import java.io.*;
import java.util.*;
public final class GattFramesTest{
 public static void main(String[] args)throws Exception{
  for(int m:new int[]{23,64,185,247,517})for(int n:new int[]{1,18,19,32,390,1100,4096,32772}){
    byte[] b=new byte[n];new Random(n).nextBytes(b);
    GattFrames f=new GattFrames();int step=GattFrames.payload(m);
    for(int i=0,k=0;i<n;i+=step,k++){
     byte[] p=GattFrames.part(b,i,step,k);if(p.length>m-3)throw new AssertionError();
     byte[] res=f.accept(p);
     if(i+step<n?res!=null:!Arrays.equals(b,res))throw new AssertionError("round trip");
    }
  }
  for(byte[] b:new byte[][]{{},{0,0},{0,1,1},new byte[513]}){
   try{new GattFrames().accept(b);throw new AssertionError();}catch(IOException ok){}
  }
  if(RadioTiming.idle(8000,true,false,false)!=60000||RadioTiming.idle(8000,true,false,true)!=30000||
     RadioTiming.idle(250,true,true,false)!=250||RadioTiming.idle(1500,false,false,false)!=1500)throw new AssertionError("quiet");
  if(RadioTiming.QUIET_LEASE_MS<=2*RadioTiming.idle(0,true,false,false))throw new AssertionError();
  System.out.println("GATT 40 framing cases, invalid sequence and negotiated idle timers OK");
 }
}
