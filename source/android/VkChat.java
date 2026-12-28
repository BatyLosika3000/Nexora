package local.phonebridge;

import java.net.URI;
import java.net.URLDecoder;

final class VkChat {
 static final String APP="com.vkontakte.android";
 static final String MESSENGER="com.vk.im";
 static String peer(String url){
  try{
   URI u=new URI(url);
   if(u.getUserInfo()!=null||u.getPort()!=-1||!("https".equalsIgnoreCase(u.getScheme())||"http".equalsIgnoreCase(u.getScheme())))return null;
   String host=LinkTarget.host(u.getHost());
   if(!host.matches("((www|m)\\.)?vk\\.(com|ru)"))return null;
   String path=u.getPath().replaceFirst("/$","");
   String v=null;
   if(path.startsWith("/im/convo/"))v=path.substring("/im/convo/".length());
   else if((path.equals("/im")||path.equals("/mail"))&&u.getRawQuery()!=null){
    for(String arg:u.getRawQuery().split("&")){
     if(!arg.startsWith("sel=")&&!arg.startsWith("peer=")&&!arg.startsWith("peer_id=")&&!arg.startsWith("chat="))continue;
     if(v!=null)return null;
     v=(arg.startsWith("chat=")?"c":"")+URLDecoder.decode(arg.substring(arg.indexOf("=")+1),"UTF-8");
    }
   }
   if(v==null||!v.matches("[-c]?[1-9][0-9]{0,9}"))return null;
   boolean chat=v.charAt(0)=='c';
   long id=Long.parseLong(chat?v.substring(1):v);
   if(chat)id+=2000000000L;
   if(id==2000000000L||id>Integer.MAX_VALUE||id< -1999999999L)return null;
   return Long.toString(id);
  }catch(Exception e){return null;}
 }
 static String address(String peer){
  long id=Long.parseLong(peer);
  if(id>2000000000L)return "https://vk.com/im?sel=c"+(id-2000000000L);
  return "https://vk.me/"+(id<0?"club"+(-id):"id"+peer);
 }
}
