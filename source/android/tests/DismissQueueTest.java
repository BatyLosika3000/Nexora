package local.phonebridge;

import java.util.*;

public final class DismissQueueTest {
 static String uuid(){return UUID.randomUUID().toString();}
 static void check(boolean ok){if(!ok)throw new AssertionError();}
 public static void main(String[] args){
  DismissQueue q=new DismissQueue("");
  String chat=uuid(),other=uuid(),a=uuid(),b=uuid(),c=uuid(),later=uuid();
  q.record(a,chat);q.record(b,chat);q.record(c,other);
  check(q.remove(chat)&&!q.remove(chat));
  List<String> sent=q.batch();
  check(sent.equals(Arrays.asList(a,b))&&!q.live(b)&&q.live(c));
  q.record(later,chat);
  q=new DismissQueue(q.save());
  check(q.batch().equals(sent)&&q.live(later)&&q.live(c));
  check(q.reconcile(Collections.singleton(chat),null));
  q.ack(sent);q.ack(sent);
  check(q.batch().equals(Collections.singletonList(c))&&q.live(later));
  q.ack(q.batch());
  check(q.batch().isEmpty()&&q.live(later));
  Set<String> all=new LinkedHashSet<>();
  for(int i=0;i<97;i++){String id=uuid();all.add(id);q.record(id,other);}
  check(q.remove(other));
  for(int i=0;i<4;i++){
   q=new DismissQueue(q.save());
   List<String> batch=q.batch();
   check(batch.size()==Math.min(32,all.size()));
   for(String id:batch)check(all.remove(id));
   q.ack(batch);
  }
  check(q.batch().isEmpty()&&all.isEmpty()&&q.live(later));
  System.out.println("Dismissal replay, in-flight acknowledgements, active keys and batching OK");
 }
}
