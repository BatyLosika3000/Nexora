package local.phonebridge;

// Preserve whitespace, including repeated lines in a multi-item share.
final class SharedText {
 private final StringBuilder text=new StringBuilder();
 boolean empty(){return text.length()==0;}
 void add(Object part){
  if(!(part instanceof CharSequence)||((CharSequence)part).length()==0)return;
  if(!empty())text.append('\n');
  text.append(part.toString());
 }
 public String toString(){return text.toString();}
}
