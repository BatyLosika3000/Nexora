package local.phonebridge;

import android.bluetooth.*;
import android.util.Base64;
import java.io.*;
import java.util.*;
import java.util.concurrent.*;
import javax.crypto.spec.*;
import java.security.SecureRandom;
import org.json.JSONObject;

final class Link {
 static final UUID SERVICE=UUID.fromString("22acfa9d-52bd-457e-ae5b-bf5b140ca406");
 static ScheduledThreadPoolExecutor scheduler(){
  ScheduledThreadPoolExecutor executor=new ScheduledThreadPoolExecutor(1);
  executor.setRemoveOnCancelPolicy(true);
  return executor;
 }
 static final ScheduledExecutorService watchdog=scheduler();
 static final SecureRandom rng=new SecureRandom();
 static BluetoothSocket socket;
 static String peer;
 static ScheduledFuture<?> idle;
 static void close(BluetoothSocket s){if(s!=null)try{s.close();}catch(IOException ignored){}}
 static synchronized void end(){close(socket);socket=null;peer=null;LanLink.end();}
 static synchronized JSONObject exchange(String[] p,JSONObject payload)throws Exception{
 byte[] json=Personal.identify(payload);
 if(p.length==3&&"PBL1".equals(p[0]))return LanLink.exchange(p,json);
  if(idle!=null)idle.cancel(false);
  String next=p[1]+p[2];
  boolean fresh=socket==null||!next.equals(peer)||!socket.isConnected();
  if(fresh){
   end();
   BluetoothAdapter adapter=BluetoothAdapter.getDefaultAdapter();
   if(adapter==null||!adapter.isEnabled())throw new IOException("Bluetooth");
   BluetoothDevice device=adapter.getRemoteDevice(p[1]);
   if(device.getBondState()!=BluetoothDevice.BOND_BONDED)throw new IOException("Pair");
   socket=device.createRfcommSocketToServiceRecord(SERVICE);peer=next;
  }
  BluetoothSocket current=socket;
  ScheduledFuture<?> timeout=watchdog.schedule(()->close(current),15,TimeUnit.SECONDS);
  try{
   if(fresh)current.connect();
   DataInputStream in=new DataInputStream(current.getInputStream());
   DataOutputStream out=new DataOutputStream(current.getOutputStream());
   JSONObject result=frame(p,json,in,out);
   idle=watchdog.schedule(()->close(current),35,TimeUnit.SECONDS);
   return result;
  }catch(Exception e){end();throw e;}
  finally{timeout.cancel(false);}
 }
 static JSONObject frame(String[] p,byte[] json,DataInputStream in,DataOutputStream out)throws Exception{
   SecretKeySpec key=new SecretKeySpec(Base64.decode(p[2],Base64.URL_SAFE|Base64.NO_WRAP|Base64.NO_PADDING),"AES");
   JSONObject result=new JSONObject(new String(ControlFrame.exchange(key,rng,json,in,out),"UTF-8"));
   String pc=result.optString("PC","");
   if(!pc.isEmpty()&&!pc.equals(Personal.prefs.getString("pc","")))Personal.prefs.edit().putString("pc",pc).apply();
 return result.has("ID")?result:null;
 }
}
