package local.phonebridge;

public final class UpdatePolicyTest {
 static void check(boolean ok){if(!ok)throw new AssertionError();}
 public static void main(String[] args){
  long i=UpdatePolicy.INTERVAL;
  check(!UpdatePolicy.due(i,0,i-1));
  check(UpdatePolicy.due(2*i,0,i));
  check(UpdatePolicy.due(i,2*i,0));
  check(!UpdatePolicy.due(2*i,i,2*i-1));
  check(UpdatePolicy.rateLimited(403,"0")&&UpdatePolicy.rateLimited(429,null)&&!UpdatePolicy.rateLimited(403,"42"));
  String root="https://github.com/BatyLosika3000/Nexora/releases",api="https://api.github.com/repos/BatyLosika3000/Nexora";
  ReleaseVersion v=ReleaseVersion.parse("1.2.0-alpha13");
  String target=root+"/download/v"+v.name+"/"+v.apk();
  check(target.equals(UpdatePolicy.assetURL(root,api,v,"v"+v.name,target,123)));
  for(String bad:new String[]{"https://example.com/"+v.apk(),root+"/download/v1.2.0/"+v.apk()}){
   boolean refused=false;try{UpdatePolicy.assetURL(root,api,v,"v"+v.name,bad,123);}catch(SecurityException e){refused=true;}
   check(refused);
  }
  System.out.println("Update retry timing, GitHub rate limits and public asset URL verification OK");
 }
}
