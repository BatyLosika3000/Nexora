package local.phonebridge;

import android.bluetooth.*;
import android.util.Base64;
import android.os.SystemClock;
import java.security.*;
import java.util.UUID;

// GATT is a doorbell only. A single-use random value comes from the authenticated
// Bluetooth channel. GATT never carries links, filenames, credentials or replies.
final class BleWake {
 static final UUID SERVICE=UUID.fromString("63de1b89-e09b-47b4-9f06-842aa8c166ad");
 static final UUID WAKE=UUID.fromString("7216fb42-171c-4efa-bb02-b2664a8f84d1");
 final Hotspot owner;
 final SecureRandom rng=new SecureRandom();
 BluetoothGattServer server;
 BluetoothDevice peer;
 byte[] ticket;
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
   if(!server.addService(svc))close();
  }catch(RuntimeException e){close();}
 }
 synchronized void close(){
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
    peer=null;rotate();
   }
   owner.signal(true);
  }
  public void onCharacteristicWriteRequest(BluetoothDevice d,int request,BluetoothGattCharacteristic c,boolean prepared,boolean respond,int offset,byte[] value){
   boolean ok;
   synchronized(BleWake.this){
    if(server==null||source!=server)return;
    ok=ticket!=null&&respond&&!prepared&&offset==0&&WAKE.equals(c.getUuid())&&value!=null&&MessageDigest.isEqual(ticket,value);
    if(ok){peer=d;rotate();}
    if(respond)try{server.sendResponse(d,request,ok?BluetoothGatt.GATT_SUCCESS:BluetoothGatt.GATT_FAILURE,0,null);}catch(RuntimeException ignored){}
   }
   if(ok)owner.signal(true);
  }
 }
}
