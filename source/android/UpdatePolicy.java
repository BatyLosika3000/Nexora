package local.phonebridge;

// Shared by the real updater and JVM regression tests.
final class UpdatePolicy {
 static final long INTERVAL=6*60*60*1000L;
 static boolean due(long now,long success,long attempt){
  long last=Math.max(success,attempt);
  return now<last||now-last>=INTERVAL;
 }
 static boolean rateLimited(int code,String remaining){return code==429||code==403&&"0".equals(remaining);}
 static String assetURL(String root,String api,ReleaseVersion v,String tag,String advertised,long id){
  if(v==null||ReleaseVersion.parse(tag)==null||!ReleaseVersion.parse(tag).name.equals(v.name)||id<=0)throw new SecurityException();
  String expected=root+"/download/"+tag+"/"+v.apk();
  if(!advertised.isEmpty()&&!expected.equals(advertised))throw new SecurityException();
  return advertised.isEmpty()?api+"/releases/assets/"+id:advertised;
 }
}
