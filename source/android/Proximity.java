package local.phonebridge;

import android.bluetooth.BluetoothAdapter;
import android.bluetooth.le.*;
import android.content.Context;
import android.os.*;
import android.util.Base64;
import org.json.JSONObject;
import java.nio.ByteBuffer;
import java.util.UUID;

final class Proximity {
 final Context context;
 final BleWake wake;
 final Handler main = new Handler(Looper.getMainLooper());
 volatile String status="off";
 BluetoothLeAdvertiser advertiser;
 AdvertiseCallback callback;
 String tag="";
 long until,retryAfter;
 boolean closed,lowPower,beaconOnly;
 final Runnable expire=()->{if(SystemClock.elapsedRealtime()>=until) stop();};
 Proximity(Hotspot context){this.context=context;wake=new BleWake(context);}
 boolean enabled(){
  return context.getSharedPreferences("pb",0).getBoolean("proximity",false)
   && (Build.VERSION.SDK_INT<31 || context.checkSelfPermission("android.permission.BLUETOOTH_ADVERTISE")==0);
 }
 void beacon(JSONObject b)throws Exception{
  b.put("WakeTicket",wake.token()).put("WakeLinked",wake.linked()).put("Proximity",enabled()).put("ProximityStatus",status);
 }
 void update(String next,boolean slow,boolean eventRadio,boolean eco,boolean pause){
  main.post(()->{
   if(closed)return;
   if(!enabled()||next.isEmpty()){stop();return;}
   if(beaconOnly&&SystemClock.elapsedRealtime()>=retryAfter){beaconOnly=false;stopAdvertising();}
   if(!beaconOnly)wake.start();
   int lease=eco?RadioTiming.QUIET_LEASE_MS:eventRadio?RadioTiming.EVENT_LEASE_MS:12000;
   until=SystemClock.elapsedRealtime()+lease;
   main.removeCallbacks(expire);main.postDelayed(expire,lease);
   BleData channel=wake.data;
   if(pause&&channel!=null&&channel.live&&wake.linked()){stopAdvertising();status="BLE GATT";return;}
   if(next.equals(tag)&&slow==lowPower&&(status.equals("starting")||status.startsWith("active UUID")))return;
   if(next.equals(tag)&&slow==lowPower&&SystemClock.elapsedRealtime()<retryAfter)return;
   stopAdvertising();
   tag=next;lowPower=slow;retryAfter=SystemClock.elapsedRealtime()+5000;
   try{
    byte[] data=Base64.decode(next,Base64.URL_SAFE|Base64.NO_WRAP|Base64.NO_PADDING);
    if(data.length!=16){status="invalid-token-length "+data.length;return;}
    BluetoothAdapter adapter=BluetoothAdapter.getDefaultAdapter();
    advertiser=adapter==null?null:adapter.getBluetoothLeAdvertiser();
    if(advertiser==null){status="unsupported";return;}
    ByteBuffer bytes=ByteBuffer.wrap(data);
    ParcelUuid service=new ParcelUuid(new UUID(bytes.getLong(),bytes.getLong()));
    callback=new AdvertiseCallback(){
     public void onStartSuccess(AdvertiseSettings settings){if(callback==this)status=slow?"active UUID low":"active UUID";}
     public void onStartFailure(int code){if(callback==this){status="error "+code;wake.close();beaconOnly=true;}}
    };
    status="starting";
    advertiser.startAdvertising(new AdvertiseSettings.Builder().setAdvertiseMode(slow?AdvertiseSettings.ADVERTISE_MODE_LOW_POWER:AdvertiseSettings.ADVERTISE_MODE_BALANCED)
      .setTxPowerLevel(AdvertiseSettings.ADVERTISE_TX_POWER_MEDIUM).setConnectable(!beaconOnly).build(),
      new AdvertiseData.Builder().addServiceUuid(service).build(),callback);
   }catch(Exception e){status="unavailable: "+e.getClass().getSimpleName();wake.close();beaconOnly=true;}
  });
 }
 void resetRecovery(){beaconOnly=false;retryAfter=0;stop();}
 void stopAdvertising(){
  if(advertiser!=null&&callback!=null)try{advertiser.stopAdvertising(callback);}catch(Exception ignored){}
  callback=null;advertiser=null;tag="";
 }
 void stop(){wake.close();main.removeCallbacks(expire);stopAdvertising();status="off";}
 void close(){main.post(()->{closed=true;stop();});}
}
