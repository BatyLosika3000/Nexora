package local.phonebridge;

import java.util.Locale;

final class LinkTarget {
 static final String GMAIL="com.google.android.gm";
 static final String YOUTUBE="com.google.android.youtube";
 static String host(String name){
  if(name==null)return "";
  String h=name.toLowerCase(Locale.ROOT);
  return h.endsWith(".")?h.substring(0,h.length()-1):h;
 }
 static String preferred(String name){
  switch(host(name)){
   case "mail.google.com":case "gmail.com":case "www.gmail.com":case "mail.googlemail.com":return GMAIL;
   case "youtube.com":case "www.youtube.com":case "m.youtube.com":case "youtu.be":case "music.youtube.com":return YOUTUBE;
   default:return "";
  }
 }
}
