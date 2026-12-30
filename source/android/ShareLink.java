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
 private void add(LinkedHashSet<Uri> files,Uri uri){
  if(uri==null)return;
  String authority=uri.getAuthority();
  if(!"content".equals(uri.getScheme())||authority==null||
     authority.substring(authority.lastIndexOf('@')+1).startsWith(getPackageName()+".")||
     checkUriPermission(uri,android.os.Process.myPid(),android.os.Process.myUid(),
       Intent.FLAG_GRANT_READ_URI_PERMISSION)!=android.content.pm.PackageManager.PERMISSION_GRANTED)
   throw new SecurityException();
  files.add(uri);
 }
 private void fail(String message){
  Toast.makeText(this,Lang.t(message),Toast.LENGTH_LONG).show();finish();
 }
 public void onCreate(Bundle state){
  BridgeStyle.applyTheme(this);super.onCreate(state);
  // Never replace text in an editable source, even on successful delivery.
  setResult(RESULT_CANCELED);
  Intent i=getIntent();String action=i.getAction();
  boolean selection=Intent.ACTION_PROCESS_TEXT.equals(action);
  boolean multiple=Intent.ACTION_SEND_MULTIPLE.equals(action);
  LinkedHashSet<Uri> files=new LinkedHashSet<>();
  SharedText value=new SharedText();
  try{
   if(selection){
    value.add(i.getCharSequenceExtra(Intent.EXTRA_PROCESS_TEXT));
   }else if(Intent.ACTION_VIEW.equals(action)){
    String type=i.resolveType(this);
    if(type==null||!(type.startsWith("image/")||type.equals("text/plain"))||i.getData()==null){finish();return;}
    add(files,i.getData());
   }else if(multiple||Intent.ACTION_SEND.equals(action)){
    if(multiple){
     ArrayList<Uri> list=i.getParcelableArrayListExtra(Intent.EXTRA_STREAM);
     if(list!=null)for(Uri u:list)add(files,u);
    }else add(files,i.getParcelableExtra(Intent.EXTRA_STREAM));
    if(i.getData()!=null&&"content".equals(i.getData().getScheme())&&files.isEmpty())add(files,i.getData());
    Bundle extras=i.getExtras();
    Object body=extras==null?null:extras.get(Intent.EXTRA_TEXT);
    if(body instanceof Iterable<?>)for(Object part:(Iterable<?>)body)value.add(part);
    else if(body instanceof CharSequence[])for(CharSequence part:(CharSequence[])body)value.add(part);
    else value.add(body);
    if(value.empty())value.add(html(i.getStringExtra(Intent.EXTRA_HTML_TEXT)));
    ClipData clips=i.getClipData();
    boolean readText=value.empty();
    if(clips!=null)for(int n=0;n<clips.getItemCount();n++){
     ClipData.Item item=clips.getItemAt(n);
     add(files,item.getUri());
     if(readText)value.add(item.getText()!=null?item.getText():html(item.getHtmlText()));
    }
   }else{finish();return;}
  }catch(RuntimeException e){fail("Не удалось прочитать выбранные элементы");return;}
  if(!PairStore.has()){fail("Подключи ПК");return;}
  String v=value.toString();
  if(!files.isEmpty()){
   ArrayList<Uri> selected=new ArrayList<>(files);
   CheckBox caption=new CheckBox(this);
   UploadSheet sheet=new UploadSheet(this,selected,true,()->{
    if(caption.isChecked())ClipboardBridge.send(this,v,false);
    Upload.send(this,selected);
   },this::finish);
   if(ClipboardBridge.valid(v)){
    caption.setText(Lang.t("Подпись в буфер ПК")+" · "+v);
    caption.setTextColor(sheet.style.INK);caption.setMaxLines(2);
    caption.setEllipsize(android.text.TextUtils.TruncateAt.END);
    sheet.panel.addView(caption,sheet.panel.indexOfChild(sheet.send));
   }else if(!v.isEmpty())sheet.detail.setText(Lang.t("Подпись больше 4096 байт или содержит недопустимые символы. Отправятся только файлы."));
   sheet.show();return;
  }
  if(v.isEmpty()){fail("Нужны файл, текст или ссылка и сопряжённый ПК");return;}
  String link=v.trim(),pair=PairStore.get();
  if(!selection&&DropInbox.validLink(link)){
   new AlertDialog.Builder(this).setTitle(Lang.t("Передать ссылку на компьютер?")).setMessage(link)
    .setNegativeButton(Lang.t("Отмена"),(d,w)->finish()).setNeutralButton(Lang.t("В буфер"),(d,w)->ClipboardBridge.send(this,link,true))
    .setPositiveButton(Lang.t("Отправить"),(d,w)->{
     DropInbox.worker.execute(()->{boolean ok=false;try{JSONObject r=Link.exchange(pair.split("[|]"),new JSONObject().put("LinkShare",link));ok=r!=null&&"share".equals(r.optString("ID"));}catch(Exception ignored){}final boolean sent=ok;runOnUiThread(()->{Toast.makeText(this,sent?Lang.t("Получено компьютером"):Lang.t("ПК не ответил"),1).show();finish();});});
    }).setOnCancelListener(d->finish()).show();
  }else{
   if(!ClipboardBridge.valid(v)){Toast.makeText(this,Lang.t("Текст до 4096 байт"),1).show();finish();return;}
   new AlertDialog.Builder(this).setTitle(Lang.t("Скопировать на ПК?")).setMessage(v)
    .setNegativeButton(Lang.t("Отмена"),(d,w)->finish()).setPositiveButton(Lang.t("Отправить"),(d,w)->ClipboardBridge.send(this,v,true))
    .setOnCancelListener(d->finish()).show();
  }
 }

 private static CharSequence html(String body){
  return body==null?null:android.text.Html.fromHtml(body,android.text.Html.FROM_HTML_MODE_COMPACT);
 }
}
