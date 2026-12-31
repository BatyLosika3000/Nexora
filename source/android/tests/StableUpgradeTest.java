package local.phonebridge;
public final class StableUpgradeTest {
 public static void main(String[] args) {
   String root="https://github.com/BatyLosika3000/Nexora/releases";
   String api="https://api.github.com/repos/BatyLosika3000/Nexora";
   ReleaseVersion stable=ReleaseVersion.parse("v1.3.0");
   String file="Nexora-1.3.0.apk";
   for(String v:new String[]{"1.2.1","1.3.0-alpha1","1.3.0-alpha2"}){
     ReleaseVersion previous=ReleaseVersion.parse(v);
     if(!previous.accepts(stable,false,false)||previous.accepts(stable,false,true))throw new AssertionError(v);
     if(!stable.apk().equals(file))throw new AssertionError(stable.apk());
     String u=root+"/download/v1.3.0/"+file;
     if(!UpdatePolicy.assetURL(root,api,stable,"v1.3.0",u,1L).equals(u))throw new AssertionError(u);
   }
   if(stable.accepts(stable,false,false))throw new AssertionError("identical versions");
   System.out.println("Stable 1.3.0 release candidate accepted from 1.2.1/alpha1/alpha2; drafts and self not offered");
 }
}
