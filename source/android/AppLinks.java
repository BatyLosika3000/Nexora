package local.phonebridge;

import android.app.*;
import android.content.*;
import android.content.pm.*;
import android.net.Uri;
import android.os.Build;
import android.widget.Toast;
import java.util.*;

final class AppLinks {
 private static String key(Uri u){return "link_app."+LinkTarget.host(u.getHost());}
 private static boolean start(Context c,Intent i){
  if(i==null)return false;
  try{c.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK));return true;}
  catch(RuntimeException ignored){return false;}
 }
 private static Intent view(Uri u){
  return new Intent(Intent.ACTION_VIEW,u).addCategory(Intent.CATEGORY_BROWSABLE);
 }
 static boolean open(Context c,String url){
  if(!DropInbox.validLink(url)||!CameraDrop.awake(c))return false;
  Uri u=Uri.parse(url);
  if(u.getHost()==null||u.getUserInfo()!=null)return false;
  String saved=Personal.prefs.getString(key(u),"");
  String peer=VkChat.peer(url);
  if(peer!=null&&(saved.isEmpty()||saved.equals(VkChat.APP)||saved.equals(VkChat.MESSENGER))){
   String[] targets=saved.isEmpty()?new String[]{VkChat.APP,VkChat.MESSENGER}:new String[]{saved};
   Uri chat=Uri.parse(VkChat.address(peer));
   for(String target:targets){
    if(start(c,view(chat).setPackage(target)))return true;
   }
  }
  String pkg=saved.isEmpty()?LinkTarget.preferred(u.getHost()):saved;
  if(!pkg.isEmpty()&&!pkg.equals(c.getPackageName())){
   if(start(c,view(u).setPackage(pkg)))return true;
   // An app without a web handler can still open its own main screen.
   if(!saved.isEmpty()||LinkTarget.GMAIL.equals(pkg)){
    try{
     if(start(c,c.getPackageManager().getLaunchIntentForPackage(pkg)))return true;
    }catch(RuntimeException ignored){}
   }
  }
  if(Build.VERSION.SDK_INT>=30&&start(c,view(u).addFlags(Intent.FLAG_ACTIVITY_REQUIRE_NON_BROWSER)))return true;
  return start(c,view(u));
 }
 static void choose(Activity a,String url,Runnable opened){
  if(!DropInbox.validLink(url))return;
  Uri u=Uri.parse(url);String host=LinkTarget.host(u.getHost());
  if(host.isEmpty())return;
  PackageManager pm=a.getPackageManager();
  List<ResolveInfo> apps=pm.queryIntentActivities(new Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER),0);
  apps=new ArrayList<>(apps);Collections.sort(apps,new ResolveInfo.DisplayNameComparator(pm));
  ArrayList<String> names=new ArrayList<>(),packages=new ArrayList<>();
  names.add(Lang.t("Автоматически"));packages.add("");
  for(ResolveInfo info:apps){
   if(info.activityInfo==null||!info.activityInfo.exported)continue;
   String pkg=info.activityInfo.packageName;
   if(pkg.equals(a.getPackageName())||packages.contains(pkg))continue;
   packages.add(pkg);names.add(info.loadLabel(pm)+"\n"+pkg);
  }
  int index=Math.max(0,packages.indexOf(Personal.prefs.getString(key(u),"")));
  new AlertDialog.Builder(a).setTitle(Lang.t("Открывать ")+host+Lang.t(" через"))
   .setSingleChoiceItems(names.toArray(new String[0]),index,(d,n)->{
    d.dismiss();
    SharedPreferences.Editor prefs=Personal.prefs.edit();
    if(n==0)prefs.remove(key(u));else prefs.putString(key(u),packages.get(n));
    prefs.apply();
    if(!open(a,url))Toast.makeText(a,Lang.t("Не удалось открыть ссылку"),Toast.LENGTH_SHORT).show();else if(opened!=null)opened.run();
   }).setNegativeButton(Lang.t("Отмена"),null).show();
 }
}
