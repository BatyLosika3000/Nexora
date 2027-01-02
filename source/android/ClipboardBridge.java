package local.phonebridge;

import android.app.*;
import android.content.*;
import android.os.*;
import android.widget.Toast;
import java.nio.charset.StandardCharsets;
import java.util.UUID;
import org.json.JSONObject;

// No clipboard listener, polling, history harvesting or persistent plaintext.
final class ClipboardBridge {
 static final int LIMIT=4096;
 static final Handler ui=new Handler(Looper.getMainLooper());
 static volatile String text="",lastId="",peer="";
 static volatile long expires;
 static boolean attempted;
 static android.net.Uri photo;
 static synchronized boolean acceptImage(Context c,String pair,String id,android.net.Uri uri){return receive(c,pair,id,"",uri);}
 static boolean valid(String v){return v!=null&&!v.isEmpty()&&v.indexOf(0)<0&&v.getBytes(StandardCharsets.UTF_8).length<=LIMIT;}
 static synchronized boolean accept(Context c,String pair,String id,String v){
  return receive(c,pair,id,v,null);}
 static synchronized boolean receive(Context c,String pair,String id,String v,android.net.Uri uri){
  if((uri==null&&!valid(v))||!DropInbox.paired(c,pair))return false;
  if(id.equals(lastId)&&pair.equals(peer))return true;
  lastId=id;photo=uri;peer=pair;text=v;attempted=false;expires=SystemClock.elapsedRealtime()+10*60*1000;
  ui.post(()->resumeOnce(c));
  ui.postDelayed(()->{synchronized(ClipboardBridge.class){if(id.equals(lastId)&&SystemClock.elapsedRealtime()>=expires)clear();}},10*60*1000);
  return true;
 }
 static synchronized void resumeOnce(Context c){if(!attempted&&copy(c,false))attempted=true;}
 static synchronized void clear(){photo=null;attempted=false;text="";peer="";lastId="";expires=0;}
 static synchronized boolean available(Context c){
  if(SystemClock.elapsedRealtime()>=expires||!DropInbox.paired(c,peer)){clear();return false;}
  return photo!=null||!text.isEmpty();
 }
 static synchronized boolean copy(Context c,boolean explicit){
  if(!available(c))return false;
  if(!c.getSystemService(PowerManager.class).isInteractive()||c.getSystemService(KeyguardManager.class).isKeyguardLocked())return false;
  try{
   c.getSystemService(ClipboardManager.class).setPrimaryClip(photo!=null?ClipData.newUri(c.getContentResolver(),"Nexora",photo):ClipData.newPlainText("Nexora",text));attempted=true;
   // Keep the latest received item in memory as a manual fallback on MIUI.
   if(explicit)Toast.makeText(c,photo!=null?"Фото скопировано":Lang.t("Текст скопирован"),Toast.LENGTH_SHORT).show();
   return true;
  }catch(Exception e){return false;}
 }
 static void sendFromClipboard(Activity a){
  try{
   ClipboardManager manager=a.getSystemService(ClipboardManager.class);
   ClipDescription d=manager.getPrimaryClipDescription();
   if(d==null){Toast.makeText(a,Lang.t("Буфер пуст"),0).show();return;}
   PersistableBundle extras=d.getExtras();
   if(extras!=null&&extras.getBoolean("android.content.extra.IS_SENSITIVE",false)){
    Toast.makeText(a,Lang.t("Содержимое помечено как конфиденциальное"),1).show();return;
   }
   ClipData clip=manager.getPrimaryClip();CharSequence v=clip==null||clip.getItemCount()==0?null:clip.getItemAt(0).getText();
   android.net.Uri uri=clip==null||clip.getItemCount()==0?null:clip.getItemAt(0).getUri();
   if(uri!=null&&"content".equals(uri.getScheme())&&d.hasMimeType("image/*")){
    new AlertDialog.Builder(a).setTitle("Передать фото в буфер ПК?").setMessage("Копия сохранится в папке входящих файлов. Для вставки используйте Ctrl+V.").setNegativeButton(Lang.t("Отмена"),null).setPositiveButton(Lang.t("Отправить"),(dlg,w)->Upload.send(a,new java.util.ArrayList<>(java.util.Collections.singletonList(uri)),true)).show();return;
   }
   if(v==null||!valid(v.toString())){Toast.makeText(a,Lang.t("Нужен текст до 4096 байт"),1).show();return;}
   String value=v.toString();
   new AlertDialog.Builder(a).setTitle(Lang.t("Передать текст в Win+V?")).setMessage(Lang.t("Только выбранный текст будет передан сопряжённому ПК."))
    .setNegativeButton(Lang.t("Отмена"),null).setPositiveButton(Lang.t("Отправить"),(d1,w)->send(a,value,false)).show();
  }catch(Exception e){Toast.makeText(a,Lang.t("Не удалось прочитать буфер. Открой Nexora"),1).show();}
 }
 static void send(Activity a,String v,boolean close){
  if(!valid(v)){Toast.makeText(a,Lang.t("Нужен текст до 4096 байт"),1).show();if(close)a.finish();return;}
  String pair=PairStore.get();
  if(!DropInbox.paired(a,pair)){Toast.makeText(a,Lang.t("Подключи ПК"),1).show();if(close)a.finish();return;}
  String id=UUID.randomUUID().toString().replace("-","");
  DropInbox.worker.execute(()->{
   boolean ok=false;
   for(int i=0;i<2&&!ok&&DropInbox.paired(a,pair);i++)try{
    JSONObject r=Link.exchange(pair.split("[|]"),new JSONObject().put("ClipboardID",id).put("ClipboardText",v));
    ok=r!=null&&id.equals(r.optString("ID"))&&"ok".equals(r.optString("Status"));
   }catch(Exception ignored){}
   final boolean success=ok;
   ui.post(()->{Toast.makeText(a,success?Lang.t("Текст передан ПК · Win+V"):Lang.t("ПК не подтвердил. Обнови Windows-версию"),1).show();if(close)a.finish();});
  });
 }
}
