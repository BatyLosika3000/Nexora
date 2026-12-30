package local.phonebridge;

import java.util.*;

// A revision has a random delivery ID. Reposting with the same Android key
// creates a new revision, which an old or retried removal must never delete.
final class DismissQueue {
 private final LinkedHashMap<String,String> active=new LinkedHashMap<>();
 private final LinkedHashSet<String> pending=new LinkedHashSet<>();
 private static final int CAP=512;
 DismissQueue(String saved){
  for(String row:saved.split("\n")){
   if(row.length()==73&&row.charAt(36)==' ')record(row.substring(0,36),row.substring(37));
   else if(row.length()==36)enqueue(row);
  }
 }
 void record(String id,String source){
  if(id.length()!=36||source.length()!=36)return;
  active.put(id,source);
  if(active.size()>CAP)active.remove(active.keySet().iterator().next());
 }
 private void enqueue(String id){
  pending.add(id);
  if(pending.size()>CAP)pending.remove(pending.iterator().next());
 }
 boolean remove(String source){return reconcile(null,source);}
 boolean reconcile(Set<String> live,String source){
  boolean changed=false;
  Iterator<Map.Entry<String,String>> it=active.entrySet().iterator();
  while(it.hasNext()){
   Map.Entry<String,String> row=it.next();
   if(live==null?row.getValue().equals(source):!live.contains(row.getValue())){
    enqueue(row.getKey());it.remove();changed=true;
   }
  }
  return changed;
 }
 boolean live(String id){return active.containsKey(id);}
 List<String> batch(){
  List<String> ids=new ArrayList<>(32);
  for(String id:pending){ids.add(id);if(ids.size()==32)break;}
  return ids;
 }
 void ack(List<String> batch){pending.removeAll(batch);}
 String save(){
  StringBuilder out=new StringBuilder();
  for(Map.Entry<String,String> item:active.entrySet())out.append(item.getKey()).append(' ').append(item.getValue()).append('\n');
  for(String id:pending)out.append(id).append('\n');
  return out.toString();
 }
}
