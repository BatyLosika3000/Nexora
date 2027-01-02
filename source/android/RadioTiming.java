package local.phonebridge;

final class RadioTiming {
 static final int QUIET_LEASE_MS=135000;
 static int idle(int normal,boolean eco,boolean busy,boolean screen){
  if(!eco||busy)return normal;
  return screen?30000:60000;
 }
 static final int EVENT_IDLE_MS=8000;
 static final int EVENT_LEASE_MS=22000;
 static int delay(boolean interactive,boolean reply,boolean preparing,boolean transfer,boolean recent,boolean linked,boolean eventRadio){
  if(preparing)return 250;
  if(transfer||recent)return 900;
  if(linked)return eventRadio?EVENT_IDLE_MS:5000;
  if(reply)return 1200;
  return interactive?1500:3000;
 }
 static int lanDelay(boolean interactive,boolean preparing,boolean transfer,boolean recent,boolean events){
  if(preparing)return 250;
  if(transfer)return 900;
  if(!events||recent)return 1500;
  return interactive?4000:EVENT_IDLE_MS;
 }
 static int retry(int failures,boolean lan){return lan&&failures>=0&&failures<5?250<<failures:backoff(failures);}
 static int backoff(int failures){
  return Math.min(12000,1000<<Math.min(4,Math.max(0,failures)));
 }
}
