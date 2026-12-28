package local.phonebridge;
import android.app.*;
import android.content.*;
import android.net.Uri;
import android.os.*;
import android.widget.*;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import org.json.JSONObject;

public final class ShareLink extends Activity {
 private boolean granted(Uri u){return u!=null&&"content".equals(u.getScheme())&&u.getAuthority()!=null&&!FolderInfo.AUTHORITY.equals(u.getAuthority())&&checkUriPermission(u,android.os.Process.myPid(),android.os.Process.myUid(),Intent.FLAG_GRANT_READ_URI_PERMISSION)==android.content.pm.PackageManager.PERMISSION_GRANTED;}
 public void onCreate(Bundle state){
  BridgeStyle.applyTheme(this);super.onCreate(state);
  Intent i=getIntent();String action=i.getAction();
  if(!Intent.ACTION_SEND.equals(action)&&!Intent.ACTION_SEND_MULTIPLE.equals(action)){finish();return;}
  LinkedHashSet<Uri> uris=new LinkedHashSet<>();
  try{
  if(Intent.ACTION_SEND_MULTIPLE.equals(action)){
   ArrayList<Uri> list=i.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
   if(list!=null)for(Uri u:list)if(u!=null){if(!granted(u))throw new SecurityException();uris.add(u);}
  }else{
   Uri u=i.getParcelableExtra(Intent.EXTRA_STREAM);if(u!=null){if(!granted(u))throw new SecurityException();uris.add(u);}
  }
  ClipData clips=i.getClipData();
  if(clips!=null)for(int n=0;n<clips.getItemCount();n++){Uri u=clips.getItemAt(n).getUri();if(u!=null){if(!granted(u))throw new SecurityException();uris.add(u);}}
  }catch(RuntimeException e){Toast.makeText(this,Lang.t("Не удалось прочитать выбранные элементы"),1).show();finish();return;}
  if(!uris.isEmpty()){
   ArrayList<Uri> selected=new ArrayList<>(uris);
   new UploadSheet(this,selected,true,()->Upload.send(this,selected),this::finish).show();return;
  }
  CharSequence value;try{value=i.getCharSequenceExtra(Intent.EXTRA_TEXT);}catch(RuntimeException e){finish();return;}
  if(value==null||!PairStore.has()){Toast.makeText(this,Lang.t("Нужны файл, текст или ссылка и сопряжённый ПК"),1).show();finish();return;}
  String v=value.toString(),link=v.trim(),pair=PairStore.get();
  if(DropInbox.validLink(link)){
   new AlertDialog.Builder(this).setTitle(Lang.t("Передать ссылку на компьютер?")).setMessage(link)
    .setNegativeButton(Lang.t("Отмена"),(d,w)->finish()).setNeutralButton(Lang.t("В буфер"),(d,w)->ClipboardBridge.send(this,link,true))
    .setPositiveButton(Lang.t("Отправить"),(d,w)->{
     DropInbox.worker.execute(()->{boolean ok=false;try{JSONObject r=Link.exchange(pair.split("[|]"),new JSONObject().put("LinkShare",link).toString().getBytes("UTF-8"));ok=r!=null&&"share".equals(r.optString("ID"));}catch(Exception ignored){}final boolean sent=ok;runOnUiThread(()->{Toast.makeText(this,sent?Lang.t("Получено компьютером"):Lang.t("ПК не ответил"),1).show();finish();});});
    }).setOnCancelListener(d->finish()).show();
  }else{
   if(!ClipboardBridge.valid(v)){Toast.makeText(this,Lang.t("Текст до 4096 байт"),1).show();finish();return;}
   new AlertDialog.Builder(this).setTitle(Lang.t("Передать текст в Win+V?")).setMessage(Lang.t("Текст будет скопирован в системный буфер обмена связанного ПК."))
    .setNegativeButton(Lang.t("Отмена"),(d,w)->finish()).setPositiveButton(Lang.t("Отправить"),(d,w)->ClipboardBridge.send(this,v,true))
    .setOnCancelListener(d->finish()).show();
  }
 }
}
