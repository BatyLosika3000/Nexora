package local.phonebridge;
import android.app.*;
import android.os.*;
import android.widget.*;
import org.json.*;
public final class InboxActivity extends Activity {
 public void onCreate(Bundle b){
  BridgeStyle.applyTheme(this);super.onCreate(b);
  BridgeStyle ui=new BridgeStyle(this);LinearLayout root=ui.screen();ui.brand(root,Lang.t("Полученные"));
  ScrollView scroll=new ScrollView(this);root.addView(scroll,new LinearLayout.LayoutParams(-1,0,1));
  LinearLayout list=ui.column();list.setPadding(ui.dp(16),0,ui.dp(16),ui.dp(18));scroll.addView(list);
  TextView hint=ui.text(list,Lang.t("Нажми, чтобы открыть. Удерживай ссылку для выбора приложения."),14,ui.MUTED);
  hint.setPadding(ui.dp(6),0,ui.dp(6),ui.dp(16));
  JSONArray entries=DropInbox.entries(this);
  if(entries.length()==0)ui.text(ui.card(list),Lang.t("Пока нет файлов и ссылок"),17,ui.INK);
  for(int i=0;i<entries.length();i++){
   JSONObject e=entries.optJSONObject(i);if(e==null)continue;
   boolean link="link".equals(e.optString("Kind"));
   LinearLayout tile=ui.card(list);
   ui.text(tile,link?Lang.t("Ссылка"):Lang.t("Файл   /   Nexora"),13,ui.ACCENT);
   TextView name=ui.text(tile,e.optString("Name"),17,ui.INK);
   name.setMaxLines(3);name.setEllipsize(android.text.TextUtils.TruncateAt.END);
   String position=DropInbox.videoTime(e);
   if(link&&!position.isEmpty())ui.text(tile,Lang.t("Продолжить видео с ")+position,15,ui.ACCENT);
   tile.setOnClickListener(v->DropInbox.open(this,e));
   if(link)tile.setOnLongClickListener(w->{AppLinks.choose(this,e.optString("URL"),()->DropInbox.showVideoTime(this,e));return true;});
  }
  LinearLayout footer=ui.column();footer.setPadding(ui.dp(16),0,ui.dp(16),ui.dp(12));root.addView(footer);
  ui.action(footer,Lang.t("Назад"),false,v->finish());
  String id=getIntent().getStringExtra("open");if(id!=null&&b==null){JSONObject e=DropInbox.find(this,id);if(e!=null)DropInbox.open(this,e);}
 }
}
