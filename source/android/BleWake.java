package local.phonebridge;

import android.bluetooth.*;
import android.util.Base64;
import android.os.SystemClock;
import java.security.*;
import java.util.UUID;

// WAKE is a doorbell only. A single-use random value comes from the authenticated
// Bluetooth channel. The separate data characteristic transports encrypted frames.
final class BleWake {
 static final UUID SERVICE=UUID.fromString("63de1b89-e09b-47b4-9f06-842aa8c166ad");
 static final UUID WAKE=UUID.fromString("7216fb42-171c-4efa-bb02-b2664a8f84d1");
 final Hotspot owner;
 final SecureRandom rng=new SecureRandom();
 BluetoothGattServer server;
 BluetoothDevice peer;
 byte[] ticket;
 volatile BleData data;
 BluetoothGattCharacteristic channel;
 BluetoothDevice mtuPeer;
 int mtu=23;
 synchronized void resetData(){BleData d=data;data=null;if(d!=null)d.end();}
 synchronized void failed(BleData d){
  if(d!=data)return;
  resetData();
  // Retire this GATT instance. The next authenticated classic beacon negotiates again.
  close();owner.signal(true);
 }
 long retry;
 BleWake(Hotspot h){owner=h;}
 synchronized String token(){return ticket==null?"":Base64.encodeToString(ticket,Base64.NO_WRAP);}
 synchronized boolean linked(){return peer!=null;}
 void rotate(){ticket=new byte[16];rng.nextBytes(ticket);}
 synchronized void start(){
  if(server!=null||SystemClock.elapsedRealtime()<retry)return;
  retry=SystemClock.elapsedRealtime()+5000;
  try{
   Callbacks cb=new Callbacks();
   server=owner.getSystemService(BluetoothManager.class).openGattServer(owner,cb);
   if(server==null)return;
   cb.source=server;
   BluetoothGattService svc=new BluetoothGattService(SERVICE,BluetoothGattService.SERVICE_TYPE_PRIMARY);
   svc.addCharacteristic(new BluetoothGattCharacteristic(WAKE,BluetoothGattCharacteristic.PROPERTY_WRITE,BluetoothGattCharacteristic.PERMISSION_WRITE));
   channel=BleData.characteristic();svc.addCharacteristic(channel);
   if(!server.addService(svc))close();
  }catch(RuntimeException e){close();}
 }
 synchronized void close(){
  resetData();mtu=23;mtuPeer=null;channel=null;
  BluetoothGattServer old=server;server=null;peer=null;ticket=null;
  if(old!=null)try{old.close();}catch(RuntimeException ignored){}
 }
 final class Callbacks extends BluetoothGattServerCallback {
  BluetoothGattServer source;
  public void onServiceAdded(int status,BluetoothGattService svc){
   synchronized(BleWake.this){
    if(source!=server||server==null)return;
    if(status!=BluetoothGatt.GATT_SUCCESS){close();return;}
    rotate();
   }
   owner.signal();
  }
  public void onConnectionStateChange(BluetoothDevice d,int status,int state){
   synchronized(BleWake.this){
    if(server!=source||state!=BluetoothProfile.STATE_DISCONNECTED||!d.equals(peer))return;
    resetData();peer=null;mtuPeer=null;mtu=23;rotate();
   }
   owner.signal(true);
  }
  public void onMtuChanged(BluetoothDevice d,int value){
   synchronized(BleWake.this){if(source!=server||server==null||peer!=null&&!d.equals(peer))return;
    mtuPeer=d;mtu=value;if(data!=null&&data.peer.equals(d))data.mtu=value;}
  }
  public void onNotificationSent(BluetoothDevice d,int status){
   BleData x=data;if(x!=null&&x.server==source&&x.peer.equals(d))x.sent.offer(status);
  }
  public void onDescriptorReadRequest(BluetoothDevice d,int request,int offset,BluetoothGattDescriptor desc){
   synchronized(BleWake.this){
    if(source!=server||server==null)return;
    boolean ok=offset==0&&BleData.CCC.equals(desc.getUuid())&&d.equals(peer);
    try{server.sendResponse(d,request,ok?BluetoothGatt.GATT_SUCCESS:BluetoothGatt.GATT_FAILURE,0,ok&&data!=null?BluetoothGattDescriptor.ENABLE_INDICATION_VALUE:BluetoothGattDescriptor.DISABLE_NOTIFICATION_VALUE);}catch(RuntimeException ignored){}
   }
  }
  public void onDescriptorWriteRequest(BluetoothDevice d,int request,BluetoothGattDescriptor desc,boolean prepared,boolean respond,int offset,byte[] value){
   synchronized(BleWake.this){
    if(source!=server||server==null)return;
    boolean ok=d.equals(peer)&&respond&&!prepared&&offset==0&&BleData.CCC.equals(desc.getUuid())&&BleData.DATA.equals(desc.getCharacteristic().getUuid());
    if(ok&&java.util.Arrays.equals(value,BluetoothGattDescriptor.ENABLE_INDICATION_VALUE)){
     resetData();data=new BleData(server,d,channel,d.equals(mtuPeer)?mtu:23);
    }else if(ok&&java.util.Arrays.equals(value,BluetoothGattDescriptor.DISABLE_NOTIFICATION_VALUE)){resetData();owner.signal(true);}
    else ok=false;
    if(respond)try{server.sendResponse(d,request,ok?BluetoothGatt.GATT_SUCCESS:BluetoothGatt.GATT_FAILURE,0,null);}catch(RuntimeException ignored){}
   }
  }
  public void onCharacteristicWriteRequest(BluetoothDevice d,int request,BluetoothGattCharacteristic c,boolean prepared,boolean respond,int offset,byte[] value){
   boolean ok;
   synchronized(BleWake.this){
    if(server==null||source!=server)return;
    if(BleData.DATA.equals(c.getUuid())){
     boolean first=data!=null&&!data.ready;
     ok=data!=null&&d.equals(peer)&&respond&&!prepared&&offset==0&&data.accept(value);
     if(respond)try{server.sendResponse(d,request,ok?BluetoothGatt.GATT_SUCCESS:BluetoothGatt.GATT_FAILURE,0,null);}catch(RuntimeException ignored){}
     if(ok&&first&&data.ready)owner.signal(true);
     return;
    }
    ok=ticket!=null&&respond&&!prepared&&offset==0&&WAKE.equals(c.getUuid())&&value!=null&&MessageDigest.isEqual(ticket,value);
    if(ok){if(!d.equals(peer))resetData();peer=d;rotate();}
    if(respond)try{server.sendResponse(d,request,ok?BluetoothGatt.GATT_SUCCESS:BluetoothGatt.GATT_FAILURE,0,null);}catch(RuntimeException ignored){}
   }
   if(ok)owner.signal(true);
  }
 }
}
