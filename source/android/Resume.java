package local.phonebridge;

import android.content.*;
import android.os.Build;

public final class Resume extends BroadcastReceiver {
 static void resume(Context c) {
  Relay.ensureConnected(c);
  SharedPreferences p=c.getSharedPreferences("pb",0);
  if(!p.getBoolean("automatic",false)||!PairStore.has()||Hotspot.instance!=null)return;
  if(!PairStore.lan()&&Build.VERSION.SDK_INT>=31&&c.checkSelfPermission("android.permission.BLUETOOTH_CONNECT")!=0)return;
  try {c.startForegroundService(new Intent(c,Hotspot.class));}
  catch(IllegalStateException|SecurityException ex){
   p.edit().putString("status",Lang.t("Открой Nexora для возобновления связи")).apply();
  }
 }
 static void disable(Context c){
  c.getSharedPreferences("pb",0).edit().putBoolean("automatic",false).apply();
  DropInbox.clearPending(c);
  c.stopService(new Intent(c,Hotspot.class));
 }
 public void onReceive(Context c,Intent i){
  if(Intent.ACTION_BOOT_COMPLETED.equals(i.getAction())||Intent.ACTION_MY_PACKAGE_REPLACED.equals(i.getAction())){
   Relay.beginRecovery(c);resume(c);
  }
 }
}
