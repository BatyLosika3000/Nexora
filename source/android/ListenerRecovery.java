package local.phonebridge;

// Main-thread policy. A denied grant never starts a binding attempt.
final class ListenerRecovery {
 static final int CONNECTED=1, WAITING=2, DENIED=3;
 private static final long[] DELAYS={2000,4000,8000,16000,60000,120000,300000};
 int attempts;
 long due;
 void reset(){attempts=0;due=0;}
 boolean request(long now,boolean granted,boolean connected){
  if(!granted||connected){reset();return false;}
  if(now<due)return false;
  due=now+DELAYS[Math.min(attempts,DELAYS.length-1)];
  attempts=Math.min(attempts+1,DELAYS.length);
  return true;
 }
 boolean stalled(){return attempts>=4;}
 boolean refreshComponent(){return attempts==3;}
}
