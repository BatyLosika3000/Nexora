package local.phonebridge;

import android.bluetooth.*;
import android.os.*;
import java.util.concurrent.*;
import java.io.*;
import java.util.UUID;
import org.json.JSONObject;

// The same ControlFrame exchange used by RFCOMM. No unencrypted app payloads.
final class BleData {
 static final UUID DATA=UUID.fromString("2a49e885-c3eb-4ca3-90ac-e97d6771e6c1");
 static final UUID CCC=UUID.fromString("00002902-0000-1000-8000-00805f9b34fb");
 static BluetoothGattCharacteristic characteristic(){
  BluetoothGattCharacteristic c=new BluetoothGattCharacteristic(DATA,BluetoothGattCharacteristic.PROPERTY_WRITE|BluetoothGattCharacteristic.PROPERTY_INDICATE,BluetoothGattCharacteristic.PERMISSION_WRITE);
  c.addDescriptor(new BluetoothGattDescriptor(CCC,BluetoothGattDescriptor.PERMISSION_WRITE|BluetoothGattDescriptor.PERMISSION_READ));return c;
 }
 final BluetoothGattServer server;
 final BluetoothDevice peer;
 final BluetoothGattCharacteristic channel;
 final GattFrames frames=new GattFrames();
 final ArrayBlockingQueue<byte[]> input=new ArrayBlockingQueue<>(3);
 final ArrayBlockingQueue<Integer> sent=new ArrayBlockingQueue<>(1);
 volatile boolean live=true,ready;
 volatile int mtu;
 int stage;
 long deadline;
 BleData(BluetoothGattServer s,BluetoothDevice d,BluetoothGattCharacteristic c,int max){server=s;peer=d;channel=c;mtu=max;}
 void end(){live=false;ready=false;input.clear();input.offer(new byte[0]);sent.offer(-1);}
 synchronized boolean accept(byte[] chunk){
  if(!live)return false;
  try{
   byte[] b=frames.accept(chunk);if(b==null)return true;
   if(stage==0?b.length!=32:b.length<32||java.nio.ByteBuffer.wrap(b).getInt()!=b.length-4)throw new IOException("GATT header");
   if(!input.offer(b))throw new IOException("GATT queue");
   stage=1-stage;ready=true;return true;
  }catch(IOException e){end();return false;}
 }
 boolean fits(int bytes){return live&&ready&&bytes+32<=Math.min(4096,Math.max(1080,18*GattFrames.payload(mtu)));}
 long left()throws IOException{
  long remaining=deadline-SystemClock.elapsedRealtime();
  if(!live||remaining<=0)throw new IOException("GATT timeout");return remaining;
 }
 byte[] readBlock()throws IOException{
  try{byte[] b=input.poll(left(),TimeUnit.MILLISECONDS);if(b==null||b.length==0||!live)throw new IOException("GATT receive");return b;}
  catch(InterruptedException e){Thread.currentThread().interrupt();throw new InterruptedIOException();}
 }
 void transmit(byte[] b)throws IOException{
  int step=GattFrames.payload(mtu);
  for(int off=0,seq=0;off<b.length;off+=step,seq++){
   left();byte[] part=GattFrames.part(b,off,step,seq);
   boolean ok;
   if(Build.VERSION.SDK_INT>=33)ok=server.notifyCharacteristicChanged(peer,channel,true,part)==BluetoothStatusCodes.SUCCESS;
   else ok=channel.setValue(part)&&server.notifyCharacteristicChanged(peer,channel,true);
   if(!ok)throw new IOException("GATT send");
   try{Integer status=sent.poll(left(),TimeUnit.MILLISECONDS);if(status==null||status!=BluetoothGatt.GATT_SUCCESS||!live)throw new IOException("GATT ack");}
   catch(InterruptedException e){Thread.currentThread().interrupt();throw new InterruptedIOException();}
  }
 }
 // Link serializes all transactions, while binder callbacks only enqueue frames.
 JSONObject exchange(String[] p,byte[] json)throws Exception{
  deadline=SystemClock.elapsedRealtime()+(mtu>=100?2300:3800);
  DataInputStream in=new DataInputStream(new InputStream(){
   byte[] b=new byte[0];int offset;
   public int read()throws IOException{if(offset==b.length){b=readBlock();offset=0;}return b[offset++]&255;}
   public int read(byte[] dst,int start,int len)throws IOException{
    if(len==0)return 0;
    if(offset==b.length){b=readBlock();offset=0;}
    int n=Math.min(b.length-offset,len);System.arraycopy(b,offset,dst,start,n);offset+=n;return n;
   }
  });
  DataOutputStream out=new DataOutputStream(new OutputStream(){
   public void write(int v)throws IOException{throw new IOException("single byte");}
   public void write(byte[] b,int off,int n)throws IOException{
    if(off!=0||n!=b.length)throw new IOException("partial frame");
    transmit(b);
   }
  });
  return Link.frame(p,json,in,out);
 }
}
