package local.phonebridge;

import android.content.Intent;
import android.content.pm.PackageManager;
import android.content.pm.ResolveInfo;
import android.text.Editable;
import android.text.TextWatcher;
import android.widget.Button;
import android.widget.CheckBox;
import android.widget.EditText;
import android.widget.LinearLayout;
import java.text.Collator;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.Locale;

// Query only when Notifications is opened. Reuse rows when filtering.
final class AppChoices {
 private static final int PAGE=24;
 private final Main owner;
 private final EditText search;
 private final LinearLayout rows;
 private final Button more;
 private final ArrayList<Choice> entries=new ArrayList<>();
 private int limit=PAGE;
 private boolean started,failed;

 static final class Choice {
  final String id,label,key;
  Choice(String id,String label){
   this.id=id;this.label=label;
   key=(label+" "+id).toLowerCase(Locale.ROOT);
  }
 }
 AppChoices(Main owner,LinearLayout parent,EditText search){
  this.owner=owner;this.search=search;
  rows=owner.ui.column();parent.addView(rows);
  more=owner.ui.action(parent,"",false,v->{
   if(failed){started=false;open();return;}
   limit+=PAGE;render();
  });
  search.addTextChangedListener(new TextWatcher(){
   public void beforeTextChanged(CharSequence t,int a,int b,int c){}
   public void onTextChanged(CharSequence t,int a,int b,int c){}
   public void afterTextChanged(Editable text){limit=PAGE;if(!failed)render();}
  });
 }
 void open(){
  if(started)return;
  started=true;failed=false;
  more.setVisibility(Button.VISIBLE);more.setEnabled(false);
  more.setText(DockStyle.tr("Загрузка…","Loading…"));
  PackageManager pm=owner.getApplicationContext().getPackageManager();
  String self=owner.getPackageName();
  new Thread(()->{
   ArrayList<Choice> apps=new ArrayList<>();
   try{
    HashSet<String> seen=new HashSet<>();
    Intent query=new Intent(Intent.ACTION_MAIN).addCategory(Intent.CATEGORY_LAUNCHER);
    for(ResolveInfo info:pm.queryIntentActivities(query,0)){
     if(info.activityInfo==null)continue;
     String id=info.activityInfo.packageName;
     if(id==null||id.equals(self)||!seen.add(id))continue;
     String label=id;
     try{CharSequence text=info.loadLabel(pm);if(text!=null)label=text.toString();}catch(RuntimeException ignored){}
     apps.add(new Choice(id,label));
    }
    Collator order=Collator.getInstance();
    apps.sort((a,b)->order.compare(a.label,b.label));
   }catch(RuntimeException e){
    owner.runOnUiThread(()->{
     if(owner.isFinishing()||owner.isDestroyed())return;
     failed=true;more.setEnabled(true);more.setVisibility(Button.VISIBLE);
     more.setText(DockStyle.tr("Загрузить список ещё раз","Retry loading apps"));
    });
    return;
   }
   owner.runOnUiThread(()->{
    if(owner.isFinishing()||owner.isDestroyed())return;
    entries.addAll(apps);more.setEnabled(true);render();
   });
  },"Nexora-apps").start();
 }
 private void render(){
  String query=search.getText().toString().trim().toLowerCase(Locale.ROOT);
  int shown=0;boolean extra=false;
  for(Choice item:entries){
   if(!item.key.contains(query))continue;
   if(shown>=limit){extra=true;break;}
   CheckBox row=(CheckBox)rows.getChildAt(shown++);
   if(row==null){row=new CheckBox(owner);owner.ui.toggle(row);rows.addView(row);}
   row.setOnCheckedChangeListener(null);
   row.setText(item.label);
   String key="allow:"+item.id;
   row.setChecked(owner.p.getBoolean(key,false));
   row.setOnCheckedChangeListener((v,on)->{
    owner.p.edit().putBoolean(key,on).apply();
    MediaBridge.changed();
   });
  }
  if(rows.getChildCount()>shown)rows.removeViews(shown,rows.getChildCount()-shown);
  more.setText(shown==0?DockStyle.tr("Приложения не найдены","No apps found"):DockStyle.tr("Показать ещё","Show more"));
  more.setEnabled(extra);more.setVisibility(extra||shown==0?Button.VISIBLE:Button.GONE);
 }
}
