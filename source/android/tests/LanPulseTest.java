package local.phonebridge;
public final class LanPulseTest {
 public static void main(String[] args) {
  LanPulse p=new LanPulse();String pc="192.168.1.2";
  byte[] a=new byte[16],b=new byte[16];b[0]=1;
  if(!p.issue(pc,10,a)||p.confirmed(pc,11)||p.issue(pc,20,b))throw new AssertionError("probe");
  if(p.accept("192.168.1.3",20,a,16)||p.accept(pc,20,b,16)||p.accept(pc,20,a,15))throw new AssertionError("mismatch");
  if(!p.accept(pc,21,a,16)||p.accept(pc,22,a,16)||!p.confirmed(pc,23))throw new AssertionError("replay");
  if(!p.issue(pc,40,b)||p.accept(pc,40+RadioTiming.QUIET_LEASE_MS,b,16)||p.confirmed(pc,180021))throw new AssertionError("expire");
  if(!p.issue(pc,190000,b))throw new AssertionError("probe retry");
  p.reset();if(p.accept(pc,190001,b,16))throw new AssertionError("network change");
  if(RadioTiming.lanDelay(false,false,false,false,true)!=8000||RadioTiming.lanDelay(false,false,false,false,false)!=1500||
   RadioTiming.lanDelay(true,false,true,false,true)!=900||RadioTiming.lanDelay(true,true,false,false,true)!=250)throw new AssertionError("timing");
  System.out.println("LAN event validation, loss, replay, expiry, reset and fallback OK");
 }
}
