package local.phonebridge;
public final class RadioTimingTest {
 public static void main(String[] args) {
  if(RadioTiming.delay(false,false,false,false,false,true,true)!=8000)throw new AssertionError("event heartbeat");
  if(RadioTiming.EVENT_LEASE_MS<=2*RadioTiming.EVENT_IDLE_MS)throw new AssertionError("lease");
  if(RadioTiming.retry(0,true)!=250||RadioTiming.retry(1,true)!=500||RadioTiming.retry(8,true)!=12000||RadioTiming.retry(0,false)!=1000)throw new AssertionError("LAN retry");
  if(RadioTiming.backoff(0)!=1000||RadioTiming.backoff(10)!=12000)throw new AssertionError("backoff");
  if(RadioTiming.delay(true,false,true,false,false,true,true)!=250)throw new AssertionError("preparing");
  System.out.println("Persistent BLE timing OK");
 }
}
