package local.phonebridge;

import android.service.notification.StatusBarNotification;
import java.util.*;
import org.json.*;

// Persist only opaque identifiers. The pair tag isolates the queue after
// unpairing. Both transports use the existing authenticated exchange.
final class DismissSync {
 static String owner="";
 static DismissQueue queue;
 static String source(String key){
  return UUID.nameUUIDFromBytes((Personal.id+"\n"+key).getBytes(java.nio.charset.StandardCharsets.UTF_8)).toString();
 }
 static boolean load(String pair){
  if(pair.isEmpty())return false;
  try{
   String tag=DropInbox.pairTag(pair);
   if(queue==null||!tag.equals(owner)){
    owner=tag;
    queue=new DismissQueue(tag.equals(Personal.prefs.getString("close_owner",""))?Personal.prefs.getString("close_queue",""):"");
   }
   return true;
  }catch(Exception e){return false;}
 }
 static void save(){Personal.prefs.edit().putString("close_owner",owner).putString("close_queue",queue.save()).apply();}
 static synchronized void posted(String pair,String id,String key){
  if(!key.isEmpty()&&load(pair)){queue.record(id,key);save();}
 }
 static synchronized boolean live(String pair,String id){return !load(pair)||queue.live(id);}
 static void removed(String key){change(source(key),null);}
 static void reconcile(StatusBarNotification[] all){
  if(all==null)return;
  Set<String> live=new HashSet<>();
  for(StatusBarNotification n:all)if(n!=null)live.add(source(n.getKey()));
  change(null,live);
 }
 static void change(String key,Set<String> live){
  String pair=PairStore.get();
  synchronized(DismissSync.class){
   if(!load(pair))return;
   if(queue.reconcile(live,key))save();
   else if(live==null)return;
   if(queue.batch().isEmpty())return;
  }
  Hotspot h=Hotspot.instance;
  if(h!=null)h.signal(true);else Relay.worker.execute(()->flush(pair));
 }
 static void flush(String pair){
  try{
   if(!pair.equals(PairStore.get()))return;
   JSONObject packet=new JSONObject();
   Batch batch=attach(pair,packet);
   if(batch==null)return;
   JSONObject response=Link.exchange(pair.split("[|]"),packet);
   if(response!=null)ack(batch,response);
  }catch(Exception ignored){} // Retries on the next heartbeat or listener reconnect.
 }
 static final class Batch{
  final String tag,token=UUID.randomUUID().toString();
  final List<String> ids;
  Batch(String owner,List<String> items){tag=owner;ids=items;}
 }
 static synchronized Batch attach(String pair,JSONObject packet)throws Exception{
  if(!load(pair))return null;
  List<String> ids=queue.batch();if(ids.isEmpty())return null;
  Batch batch=new Batch(owner,ids);
  packet.put("ClosedIDs",new JSONArray(ids)).put("CloseBatch",batch.token);
  return batch;
 }
 static void ack(Batch b,JSONObject response){
  if(b==null||!b.token.equals(response.optString("ClosedAck")))return;
  synchronized(DismissSync.class){
   if(!b.tag.equals(owner)||queue==null)return;
   queue.ack(b.ids);save();
   if(queue.batch().isEmpty())return;
  }
  Hotspot h=Hotspot.instance;if(h!=null)h.signal(true);else Relay.worker.execute(()->flush(PairStore.get()));
 }
}
