package local.phonebridge;
public final class ReleaseVersionTest{
 public static void main(String[] args){
  ReleaseVersion stable=ReleaseVersion.parse("1.2.0"),alpha=ReleaseVersion.parse("v1.2.0-alpha10"),next=ReleaseVersion.parse("1.2.0-alpha11");
  if(!alpha.accepts(stable,false,false)||!alpha.accepts(next,true,false)||next.accepts(alpha,true,false)||alpha.accepts(next,true,true)||stable.accepts(ReleaseVersion.parse("1.2.1-rc1"),true,false))throw new AssertionError();
  if(!alpha.apk().equals("Nexora-1.2.0-alpha10.apk")||!ReleaseVersion.safeHost("release-assets.githubusercontent.com")||ReleaseVersion.safeHost("github.com.evil.example"))throw new AssertionError();
  for(String bad:new String[]{"../1.2.0","1.2.0-alpha0","1.2.0\n","1.2","1.2.3-beta12345678","1.2.3-rc7.apk"})if(ReleaseVersion.parse(bad)!=null)throw new AssertionError(bad);
  System.out.println("Release order, asset names and redirect hosts OK");
 }
}
