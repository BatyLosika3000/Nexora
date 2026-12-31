package local.phonebridge;
public final class ListenerRecoveryTest {
 static void check(boolean ok){if(!ok)throw new AssertionError();}
 public static void main(String[] args){
  ListenerRecovery p=new ListenerRecovery();
  check(!p.request(0,false,false)&&p.attempts==0);
  int refresh=0;
  for(long time:new long[]{0,2000,6000,14000,30000,90000,210000,510000}){
   check(p.request(time,true,false));if(p.refreshComponent())refresh++;
   check(!p.request(time+1,true,false)&&!p.request(p.due-1,true,false));
  }
  check(refresh==1&&p.stalled()&&p.due==810000);
  check(!p.request(510050,true,true)&&p.attempts==0&&!p.stalled());
  check(p.request(510060,true,false));
  check(!p.request(510070,false,false)&&p.due==0);
  check(p.request(510080,true,false));
  p.reset();check(p.request(510081,true,false));
  System.out.println("Listener retry, backoff, permission, reconnection and explicit restart OK");
 }
}
