package local.phonebridge;
import android.app.*;
import android.provider.Settings;
import android.net.Uri;
import android.bluetooth.*;
import android.content.*;
import android.content.pm.*;
import android.os.*;
import android.widget.*;
import android.view.*;
import java.util.*;

public class Main extends Activity {
 LinearLayout box;
 SharedPreferences p;
 TextView status,hot,replyInfo,recoverInfo,lanAddress;
 Button retryRelay;
 Button receivedClipboard,updateHome,installUpdate,checkUpdate;
 TextView updateStatus;
 ReleaseVersion clientVersion;
 static volatile Main active;
 CheckBox lockedReplies;
 Handler timer=new Handler(Looper.getMainLooper());
 static void setIfChanged(TextView v,String text){
  if(v!=null&&!android.text.TextUtils.equals(v.getText(),text))v.setText(text);
 }
 Boolean lastConnected;
 Runnable refresh=new Runnable(){public void run(){
 if(active!=Main.this||isFinishing()||isDestroyed())return;
 Relay.ensureConnected(Main.this);
 boolean access=Relay.accessGranted(Main.this);
 setIfChanged(computer,p.getString("pc",paired()?Lang.t("Привязанный ПК"):Lang.t("Подключи компьютер")));
 setIfChanged(status,Lang.status(p.getString("status","Открой Nexora на ПК и отсканируй QR-код")));
 setIfChanged(recoverInfo,!access?Lang.t("Нет доступа к уведомлениям"):Relay.connected?Lang.t("Служба подключена"):Relay.recovery.stalled()?DockStyle.tr("Доступ есть. Android пока не подключил службу. Повторим автоматически.","Access granted. Android has not connected the service yet. Retrying automatically."):Lang.t("Восстанавливаю связь"));
 retryRelay.setVisibility(access&&!Relay.connected?View.VISIBLE:View.GONE);
 setIfChanged(replyInfo,Lang.status(Relay.replyStatus));replyInfo.setVisibility(Relay.replyStatus.isEmpty()?View.GONE:View.VISIBLE);
 if(lockedReplies!=null){
  boolean can=Build.VERSION.SDK_INT>=31&&p.getBoolean("replies",false)&&PairStore.has();
  lockedReplies.setEnabled(can);
  if(lockedReplies.isChecked()!=(can&&p.getBoolean("replies_locked",false)))lockedReplies.setChecked(can&&p.getBoolean("replies_locked",false));
 }
 Hotspot h=Hotspot.instance;
 if(lanAddress!=null){lanAddress.setVisibility(PairStore.lan()?View.VISIBLE:View.GONE);if(PairStore.lan())setIfChanged(lanAddress,Lang.t("IP телефона: ")+LanLink.localAddress());}
 boolean linked=h!=null&&(PairStore.lan()?LanLink.connected():h.proximity.wake.linked());
 setIfChanged(connection,linked?(h.eco&&!PairStore.lan()?Lang.t("На связи · Bluetooth")+" LE":Lang.t(PairStore.lan()?"На связи · локальная сеть":"На связи · Bluetooth")):h!=null?Lang.t("Автосвязь включена"):Lang.t("Нет автосвязи"));
 if(lastConnected==null||lastConnected!=linked){lastConnected=linked;
 connection.setTextColor(linked?ui.palette.success:ui.MUTED);
 connectionLine.setBackground(ui.shape(linked?ui.palette.success:ui.palette.outline,3));
 }
 setIfChanged(hot,DropInbox.transfer);hot.setVisibility(DropInbox.transfer.isEmpty()?View.GONE:View.VISIBLE);
 if(receivedClipboard!=null)receivedClipboard.setEnabled(ClipboardBridge.available(Main.this));
 AndroidUpdates.render(Main.this);
 timer.postDelayed(this,page==0?1500:3500);
 }};
 BridgeStyle ui;
 final ScrollView[] pages=new ScrollView[3];
 final Button[] nav=new Button[3];
 int page;
 LinearLayout content;
 TextView computer,connection;
 View connectionLine;
 void section(String title){box=ui.card(content);ui.text(box,title,19,ui.INK);}
 AppChoices appChoices;
 int navGeneration;
 void select(int n,boolean motion){
  if(n==1&&appChoices!=null)appChoices.open();
  int old=page;
  int generation=++navGeneration;page=n;
  boolean animate=p.getBoolean("ui_motion",true)&&motion&&old!=n&&android.animation.ValueAnimator.areAnimatorsEnabled();
  for(int i=0;i<3;i++){
   boolean on=i==n;
   ScrollView v=pages[i];v.animate().cancel();v.setAlpha(1);v.setTranslationY(0);
   v.setVisibility(on||animate&&i==old?View.VISIBLE:View.GONE);
   v.setImportantForAccessibility(on?View.IMPORTANT_FOR_ACCESSIBILITY_AUTO:View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS);
   ui.nav(nav[i],i,on);
  }
  ScrollView v=pages[n];v.bringToFront();
  if(animate){
   ScrollView previous=pages[old];
   previous.animate().alpha(0).setDuration(240).setInterpolator(new android.view.animation.AccelerateDecelerateInterpolator()).withEndAction(()->{if(generation==navGeneration&&page!=old)previous.setVisibility(View.GONE);}).start();
   v.setAlpha(0f);v.setTranslationY(ui.dp(7));
   v.animate().alpha(1).translationY(0).setDuration(300).setInterpolator(new android.view.animation.PathInterpolator(.22f,0,.2f,1)).start();
  }
 }
 void createPage(FrameLayout frame,int i){
  ScrollView scroll=pages[i]=new ScrollView(this);frame.addView(scroll,new FrameLayout.LayoutParams(-1,-1));
  content=ui.column();content.setPadding(ui.dp(16),ui.dp(7),ui.dp(16),ui.dp(20));scroll.addView(content);scroll.setClipToPadding(false);scroll.setVerticalScrollBarEnabled(false);scroll.setFillViewport(true);
 }
 void button(String t,View.OnClickListener action){ui.action(box,t,false,action);}
 TextView label(String t,int size){return ui.text(box,t,size,ui.MUTED);}
 void scan(){
 if(PairStore.has()){Toast.makeText(this,Lang.t("Для смены ПК сначала нажми «Забыть компьютер»"),1).show();return;}
 if(networkSetup()){if(camera())startActivity(new Intent(this,Scan.class).putExtra("lan",true));return;}
 if(!granted()||!camera())return;
 BluetoothAdapter bt=BluetoothAdapter.getDefaultAdapter();
 if(bt==null||!bt.isEnabled()||bt.getBondedDevices().isEmpty()){
 Toast.makeText(this,Lang.t("Сначала включи Bluetooth и сопряги компьютер"),Toast.LENGTH_LONG).show();
 startActivity(new Intent("android.settings.BLUETOOTH_SETTINGS"));return;
 }
 ArrayList<BluetoothDevice> list=new ArrayList<>(bt.getBondedDevices());
 String[] options=new String[list.size()];
 for(int i=0;i<options.length;i++)options[i]=list.get(i).getName()+" · "+list.get(i).getAddress();
 new AlertDialog.Builder(this).setTitle(Lang.t("Выбери сопряжённый ПК")).setNeutralButton(Lang.t("Нет моего ПК"),(dialog,i)->{
  step=SetupFlow.SCAN;startActivity(new Intent(Settings.ACTION_BLUETOOTH_SETTINGS));
 }).setItems(options,(dialog,i)->startActivity(new Intent(this,Scan.class).putExtra("mac",list.get(i).getAddress()))).show();
 }
 int step;
 boolean requesting;
 AlertDialog prompt;
 boolean networkSetup(){return PairStore.lan()||(!paired()&&p.getBoolean("setup_lan",false));}
 boolean granted(){return Build.VERSION.SDK_INT<31||checkSelfPermission("android.permission.BLUETOOTH_CONNECT")==0;}
 boolean advertise(){return Build.VERSION.SDK_INT<31||checkSelfPermission("android.permission.BLUETOOTH_ADVERTISE")==0;}
 boolean apGranted(){return checkSelfPermission(Build.VERSION.SDK_INT>=33?"android.permission.NEARBY_WIFI_DEVICES":"android.permission.ACCESS_FINE_LOCATION")==0;}
 boolean camera(){return checkSelfPermission("android.permission.CAMERA")==0;}
 boolean paired(){return PairStore.has();}
 boolean notices(){return getSystemService(NotificationManager.class).isNotificationListenerAccessGranted(new ComponentName(this,Relay.class));}
 boolean miui(){return "xiaomi".equalsIgnoreCase(Build.MANUFACTURER)||"redmi".equalsIgnoreCase(Build.BRAND)||"poco".equalsIgnoreCase(Build.BRAND);}
 ArrayList<String> missing(){
  ArrayList<String> list=new ArrayList<>();
  if(!paired()&&!camera())list.add("android.permission.CAMERA");
  if(networkSetup())return list;
  if(!granted())list.add("android.permission.BLUETOOTH_CONNECT");
  if(!advertise())list.add("android.permission.BLUETOOTH_ADVERTISE");
  if(Build.VERSION.SDK_INT>=33&&!apGranted())list.add("android.permission.NEARBY_WIFI_DEVICES");
  else if(Build.VERSION.SDK_INT>=29&&Build.VERSION.SDK_INT<33&&!apGranted()){
   list.add("android.permission.ACCESS_COARSE_LOCATION");list.add("android.permission.ACCESS_FINE_LOCATION");
  }
  return list;
 }
 void applySetup(){
  if(!paired())return;
  p.edit().putBoolean("automatic",networkSetup()||granted()).putBoolean("proximity",!networkSetup()&&granted()&&advertise())
   .putBoolean("direct_wifi",!networkSetup()&&Build.VERSION.SDK_INT>=29&&apGranted()).remove("native_p2p")
   .apply();
  if(networkSetup()||granted())Resume.resume(this);
 }
 public void onRequestPermissionsResult(int code,String[] perms,int[] result){
  super.onRequestPermissionsResult(code,perms,result);
  if(code==88){requesting=false;timer.post(()->{if(active==this){applySetup();advance();}});}
 }
 void beginSetup(){
  if(requesting||prompt!=null)return;
  if(!paired()){new AlertDialog.Builder(this).setTitle(Lang.t("Как подключить компьютер?")).setItems(new String[]{Lang.t("Локальная сеть (Wi-Fi / Ethernet)"),"Bluetooth + Wi-Fi"},(d,i)->{p.edit().putBoolean("setup_lan",i==0).putBoolean("setup104",true).apply();step=SetupFlow.RUNTIME;advance();}).show();return;}
  p.edit().putBoolean("setup104",true).apply();step=SetupFlow.RUNTIME;advance();
 }
 void explain(String title,String message,Runnable action){
  prompt=new AlertDialog.Builder(this).setTitle(title).setMessage(message)
   .setPositiveButton(Lang.t("Открыть"),(d,i)->{
    prompt=null;
    try{action.run();}catch(RuntimeException e){Toast.makeText(this,Lang.t("Открой настройки Nexora вручную"),1).show();advance();}
   }).setNegativeButton(Lang.t("Пропустить"),(d,i)->{prompt=null;advance();})
   .setOnCancelListener(d->{prompt=null;step=0;}).show();
 }
 void advance(){
  if(step==0||requesting||prompt!=null||active!=this||isFinishing())return;
  ArrayList<String> need=missing();
  BluetoothAdapter bt=BluetoothAdapter.getDefaultAdapter();
  boolean enabled=!networkSetup()&&granted()&&bt!=null&&bt.isEnabled();
  boolean choose=!paired()&&camera()&&(networkSetup()||(enabled&&!bt.getBondedDevices().isEmpty()));
  android.net.wifi.WifiManager wifi=getApplicationContext().getSystemService(android.net.wifi.WifiManager.class);
  int next=SetupFlow.next(step,!need.isEmpty(),!notices(),!Settings.canDrawOverlays(this),
   miui()&&!p.getBoolean("miuiReviewed",false),wifi!=null&&!wifi.isWifiEnabled(),!networkSetup()&&granted()&&bt!=null&&(!enabled||(!paired()&&!choose&&camera())),choose);
  step=next+1;
  switch(next){
   case SetupFlow.RUNTIME:
    requesting=true;requestPermissions(need.toArray(new String[0]),88);return;
   case SetupFlow.NOTICES:
    explain(Lang.t("Уведомления"),Lang.t("Разреши Nexora читать уведомления и вернись назад. На ПК отправляются только приложения, которые ты выберешь."),
     ()->startActivity(new Intent(Settings.ACTION_NOTIFICATION_LISTENER_SETTINGS)));return;
   case SetupFlow.OVERLAY:
    explain(Lang.t("Обводка камеры"),Lang.t("Разреши Nexora показ поверх других приложений для прогресса передачи. Затем вернись назад."),
     ()->startActivity(new Intent(Settings.ACTION_MANAGE_OVERLAY_PERMISSION,Uri.parse("package:"+getPackageName()))));return;
   case SetupFlow.MIUI:
    explain(Lang.t("Запуск из фона на Xiaomi"),Lang.t("В других разрешениях Nexora разреши открывать окна в фоновом режиме для ссылок и проводника. Затем вернись назад."),
     ()->{CameraDrop.backgroundSettings(this);p.edit().putBoolean("miuiReviewed",true).apply();});return;
   case SetupFlow.WIFI:
    explain(Lang.t("Wi-Fi для передачи"),Lang.t("Включи Wi-Fi для крупных файлов. Подключаться к общей сети вручную не обязательно."),
     ()->startActivity(new Intent(Settings.ACTION_WIFI_SETTINGS)));return;
   case SetupFlow.BLUETOOTH:
    explain("Bluetooth",Lang.t("Включи Bluetooth и сопряги телефон с ноутбуком. Затем вернись в Nexora."),
     ()->startActivity(new Intent(Settings.ACTION_BLUETOOTH_SETTINGS)));return;
   case SetupFlow.SCAN:
    step=0;scan();return;
   default:
    step=0;
    if(!need.isEmpty())explain(Lang.t("Часть разрешений не выдана"),Lang.t("В разрешениях Nexora проверь доступ к устройствам поблизости и, для первого сопряжения, к камере. Затем повтори настройку."),
     ()->startActivity(new Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS,Uri.parse("package:"+getPackageName()))));
    else if(!paired())Toast.makeText(this,Lang.t(networkSetup()?"Подключи телефон к Wi-Fi и повтори сканирование QR":"Для подключения повтори настройку после сопряжения Bluetooth"),1).show();
  }
 }
 protected void onSaveInstanceState(Bundle out){
  super.onSaveInstanceState(out);out.putInt("page",page);out.putInt("step",prompt==null?step:Math.max(0,step-1));out.putBoolean("requesting",requesting);
 }
 protected void onCreate(Bundle b){
 BridgeStyle.applyTheme(this);super.onCreate(b);p=getSharedPreferences("pb",0);if(PairStore.failed())Toast.makeText(this,Lang.t("Ключ сопряжения недоступен. Перезапусти приложение или выполни сопряжение заново."),1).show();if(p.contains("pair"))p.edit().remove("pair").remove("status").apply();
 ui=new BridgeStyle(this);LinearLayout root=ui.screen();ui.brand(root,"Nexora");
 FrameLayout frame=new FrameLayout(this);root.addView(frame,new LinearLayout.LayoutParams(-1,0,1));
 LinearLayout bar=new LinearLayout(this);bar.setBackground(ui.material(ui.palette.raised,ui.PAPER,24,true));bar.setPadding(ui.dp(6),ui.dp(5),ui.dp(6),ui.dp(5));LinearLayout.LayoutParams barLp=new LinearLayout.LayoutParams(-1,-2);barLp.setMargins(ui.dp(12),ui.dp(2),ui.dp(12),ui.dp(10));root.addView(bar,barLp);
 String[] names={Lang.t("Обзор"),Lang.t("Уведомления"),Lang.t("Настройки")};
 for(int i=0;i<3;i++){
  int k=i;Button bNav=nav[i]=new Button(this);bNav.setText(names[i]);bNav.setOnClickListener(v->select(k,true));bar.addView(bNav,new LinearLayout.LayoutParams(0,-2,i==1?1.28f:1f));
 }
 if(b!=null){step=b.getInt("step");requesting=b.getBoolean("requesting");}
 createPage(frame,0);
 box=ui.card(content);
 box.setBackground(ui.material(Palette.mix(ui.PAPER,ui.ACCENT,.13),ui.PAPER,28,true));
 LinearLayout.LayoutParams lineLp=new LinearLayout.LayoutParams(ui.dp(32),ui.dp(4));lineLp.gravity=Gravity.CENTER;lineLp.bottomMargin=ui.dp(10);
 connectionLine=new View(this);connectionLine.setBackground(ui.shape(ui.palette.outline,3));box.addView(connectionLine,lineLp);
 connection=ui.text(box,Lang.t("Нет автосвязи"),13,ui.MUTED);
 computer=ui.text(box,"",25,ui.INK);
 status=ui.text(box,"",14,ui.MUTED);
 hot=ui.text(box,"",14,ui.ACCENT);
 updateHome=ui.action(box,"",true,v->AndroidUpdates.prompt(this));
 ui.action(box,Lang.english()?"PC screen":"Экран ПК",false,v->startActivity(new Intent(this,RemoteApps.class)));
 section(Lang.t("Передача"));
 label(Lang.t("Перетащи файл или вкладку к верхнему краю экрана ПК. Файлы сохраняются в Download/PhoneBridge."),15);
 ui.action(box,Lang.t("Полученные файлы и ссылки"),true,v->startActivity(new Intent(this,InboxActivity.class)));
 button(Lang.t("Открыть папку"),v->CameraDrop.openFolder(this));
 section(Lang.t("Буфер обмена"));
 button(Lang.english()?"Send clipboard · text or photo":"Из буфера на ПК · текст или фото",v->ClipboardBridge.sendFromClipboard(this));
 receivedClipboard=ui.action(box,Lang.english()?"Copy from PC":"Скопировать с ПК",false,v->ClipboardBridge.copy(this,true));
 label(Lang.t("Используй системное меню «Поделиться» для файлов и текста. Полученный текст доступен в обычном поле ввода и Gboard."),14);
 section(Lang.t("Связь с ПК"));
 lanAddress=label("",15);lanAddress.setVisibility(View.GONE);
 button(Lang.t("Проверить доставку"),v->Relay.send(this,"","Nexora",Lang.t("Проверка связи"),Lang.t("Телефон подключён")));
 button(Lang.t("Подключение и разрешения"),v->{p.edit().remove("miuiReviewed").apply();beginSetup();});
 createPage(frame,2);
 section(Lang.t("Устройства"));
 String version="1.4.0";
 try{version=getPackageManager().getPackageInfo(getPackageName(),0).versionName;}catch(android.content.pm.PackageManager.NameNotFoundException ignored){}
 label(Build.MODEL+"  ·  Android "+Build.VERSION.RELEASE+"\nNexora "+version,15);
 Button forget=ui.action(box,Lang.t("Забыть компьютер"),false,v->new AlertDialog.Builder(this).setTitle(Lang.t("Отключить компьютер?")).setMessage(Lang.t("Для новой привязки понадобится QR-код.")).setNegativeButton(Lang.t("Отмена"),null).setPositiveButton(Lang.t("Забыть"),(d,w)->{
  Resume.disable(this);Relay.clearActions();if(!PairStore.forget(p))Toast.makeText(this,Lang.t("Не удалось полностью удалить ключ. Повтори сброс."),1).show();p.edit().putBoolean("replies_locked",false).remove("setup104").remove("pc").remove("status").apply();Relay.worker.execute(Link::end);select(0,true);
 }).show());ui.style(forget,Palette.mix(ui.PAPER,ui.palette.error,.12),ui.palette.error);
 section(Lang.t("Оформление"));
 button(Lang.english()?"Language · English":"Язык · Русский",v->new AlertDialog.Builder(this).setTitle("Language / Язык").setSingleChoiceItems(new String[]{"Русский","English"},Lang.english()?1:0,(d,i)->{p.edit().putString("language",i==1?"en":"ru").apply();Hotspot h=Hotspot.instance;if(h!=null)h.refreshNotification();d.dismiss();recreate();}).setNegativeButton(Lang.t("Отмена"),null).show());
 DockEditor.themes(ui,box,ui.palette.name,name->{if(!p.contains(DockStyle.KEY))DockStyle.load().save();p.edit().putString(BridgeStyle.THEME_KEY,name).apply();recreate();});
 CheckBox animations=new CheckBox(this);ui.toggle(animations);animations.setText(DockStyle.tr("Анимации интерфейса","Interface animations"));
 animations.setChecked(p.getBoolean("ui_motion",true));animations.setOnCheckedChangeListener((v,on)->p.edit().putBoolean("ui_motion",on).apply());box.addView(animations);
 section(DockStyle.tr("Верхний док","Top dock"));
 ui.action(box,DockStyle.tr("Камера и карточки","Camera and cards"),true,v->CameraDrop.adjust(this));
 button(Lang.t("Проверить анимацию камеры"),v->CameraDrop.preview(this));
 section(DockStyle.tr("Обновления","Updates"));
 AndroidUpdates.controls(this,box);
 section(Lang.t("Служба уведомлений"));
 recoverInfo=label("",15);
 retryRelay=ui.action(box,DockStyle.tr("Переподключить службу","Reconnect service"),false,v->{
  Relay.beginRecovery(Main.this);
  Toast.makeText(Main.this,DockStyle.tr("Запрошено подключение службы","Connection requested"),Toast.LENGTH_SHORT).show();
 });
 button(Lang.t("Доступ к уведомлениям"),v->startActivity(new Intent(Settings.ACTION_NOTIFICATION_LISTENER_SETTINGS)));
 createPage(frame,1);
 section(Lang.t("Быстрые ответы"));
 CheckBox replies=new CheckBox(this);replies.setText(Lang.t("Разрешить ответы на уведомления с доверенного ПК"));replies.setChecked(p.getBoolean("replies",false));replies.setOnCheckedChangeListener((v,on)->{p.edit().putBoolean("replies",on).apply();if(!on){p.edit().putBoolean("replies_locked",false).apply();if(lockedReplies!=null)lockedReplies.setChecked(false);Relay.clearActions();Relay.startPoll(getApplicationContext());}});ui.toggle(replies);box.addView(replies);
 lockedReplies=new CheckBox(this);
 lockedReplies.setText(Lang.t("Разрешить ответы при заблокированном экране"));
 boolean canLock=Build.VERSION.SDK_INT>=31&&p.getBoolean("replies",false)&&PairStore.has();
 lockedReplies.setEnabled(canLock);lockedReplies.setChecked(canLock&&p.getBoolean("replies_locked",false));
 lockedReplies.setOnCheckedChangeListener((v,on)->{
  if(on&&(Build.VERSION.SDK_INT<31||!p.getBoolean("replies",false)||!PairStore.has())){lockedReplies.setChecked(false);return;}
  p.edit().putBoolean("replies_locked",on).apply();
 });ui.toggle(lockedReplies);box.addView(lockedReplies);
 label(Lang.t("Доверенный ПК сможет отвечать, пока телефон заблокирован. Действия, для которых Android требует аутентификацию, остаются недоступны. Android 12+."),14);
 replyInfo=label("",15);
 section(Lang.t("Приложения"));
 label(Lang.t("На компьютер поступают только уведомления выбранных приложений. Они могут содержать личные данные и коды."),14);
 EditText search=new EditText(this);search.setHint(Lang.t("Поиск приложений"));search.setHintTextColor(ui.MUTED);search.setTextColor(ui.INK);search.setTextSize(15);search.setSingleLine(true);search.setBackground(ui.material(ui.palette.field,ui.palette.field,15,true));search.setPadding(ui.dp(14),ui.dp(12),ui.dp(14),ui.dp(12));box.addView(search);
 appChoices=new AppChoices(this,box,search);
 select(b==null?0:b.getInt("page",0),false);
 }
 protected void onResume(){
  super.onResume();active=this;AndroidUpdates.resume(this);applySetup();if(!Relay.connected&&Relay.recovery.stalled())Relay.beginRecovery(this);refresh.run();
  if(!p.getBoolean("setup104",false))beginSetup();else advance();
 }
 protected void onPause(){if(active==this)active=null;timer.removeCallbacks(refresh);super.onPause();}
}
