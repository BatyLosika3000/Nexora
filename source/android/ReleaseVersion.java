package local.phonebridge;

import java.util.regex.*;

final class ReleaseVersion implements Comparable<ReleaseVersion>{
 private static final Pattern TAG=Pattern.compile("^v?(0|[1-9][0-9]{0,5})[.](0|[1-9][0-9]{0,5})[.](0|[1-9][0-9]{0,5})(?:-(alpha|beta|rc)[.]?([1-9][0-9]{0,5}))?$");
 final String name;
 final int[] parts;
 private ReleaseVersion(String s,Matcher m){
  name=s.startsWith("v")?s.substring(1):s;
  String ch=m.group(4);
  parts=new int[]{Integer.parseInt(m.group(1)),Integer.parseInt(m.group(2)),Integer.parseInt(m.group(3)),
   ch==null?4:ch.equals("rc")?3:ch.equals("beta")?2:1,ch==null?0:Integer.parseInt(m.group(5))};
 }
 static ReleaseVersion parse(String s){
  if(s==null)return null;
  Matcher m=TAG.matcher(s);return m.matches()?new ReleaseVersion(s,m):null;
 }
 public int compareTo(ReleaseVersion other){
  for(int i=0;i<parts.length;i++){int cmp=Integer.compare(parts[i],other.parts[i]);if(cmp!=0)return cmp;}
  return 0;
 }
 boolean accepts(ReleaseVersion candidate,boolean pre,boolean draft){
  return candidate!=null&&!draft&&candidate.compareTo(this)>0&&(parts[3]!=4||!pre&&candidate.parts[3]==4);
 }
 String apk(){return "Nexora-"+name+".apk";}
 static boolean safeHost(String host){
  return "api.github.com".equals(host)||"github.com".equals(host)||"release-assets.githubusercontent.com".equals(host)||"objects.githubusercontent.com".equals(host)||"github-releases.githubusercontent.com".equals(host);
 }
}
