package local.phonebridge;

import java.util.Locale;

// The position is untrusted optional metadata, not a URL or command.
final class VideoPosition {
 static long parse(Object value){
  if(!(value instanceof Number))return -1;
  double n=((Number)value).doubleValue();
  if(Double.isNaN(n)||Double.isInfinite(n)||n<0||n>604800||n!=Math.floor(n))return -1;
  return (long)n;
 }
 static String format(long s){
  if(s<0||s>604800)return "";
  return s>=3600?String.format(Locale.ROOT,"%d:%02d:%02d",s/3600,(s%3600)/60,s%60):String.format(Locale.ROOT,"%02d:%02d",s/60,s%60);
 }
}
