package local.phonebridge;

import java.security.MessageDigest;
import java.util.Arrays;

// A datagram only requests a normal authenticated poll. It never contains an
// address, command, file name, notification or any application data.
final class LanPulse {
 private byte[] current;
 private String host="";
 private long expires,confirmedUntil,retryAt;
 synchronized void reset(){current=null;host="";expires=confirmedUntil=retryAt=0;}
 synchronized boolean confirmed(String peer,long now){return peer.equals(host)&&now<confirmedUntil;}
 synchronized boolean issue(String peer,long now,byte[] ticket){
  if(!peer.equals(host))reset();
  if(peer.isEmpty()||ticket.length!=16)return false;
  boolean probe=!confirmed(peer,now);
  if(probe&&now<retryAt)return false;
  if(probe)retryAt=now+60000;
  host=peer;current=ticket;expires=now+(probe?RadioTiming.EVENT_LEASE_MS:RadioTiming.QUIET_LEASE_MS);
  return true;
 }
 synchronized boolean accept(String peer,long now,byte[] data,int length){
  if(current==null||length!=16||data.length<16||!peer.equals(host)||now>=expires)return false;
  if(!MessageDigest.isEqual(current,Arrays.copyOf(data,16)))return false;
  current=null;confirmedUntil=now+180000;return true;
 }
}
