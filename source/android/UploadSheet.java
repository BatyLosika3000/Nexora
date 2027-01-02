package local.phonebridge;

import android.app.Activity;
import android.app.Dialog;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.ColorDrawable;
import android.content.res.ColorStateList;
import android.net.Uri;
import android.view.*;
import android.view.animation.DecelerateInterpolator;
import android.widget.*;
import java.util.ArrayList;
import java.util.regex.*;

// Native, accessible controls styled in the same palette as the main UI.
final class UploadSheet {
 final Activity a;
 final BridgeStyle style;
 final Dialog dialog;
 final LinearLayout panel;
 final TextView title, detail, count, transport;
 final ProgressBar progress;
 final Button cancel, send;
 UploadSheet(Activity a,ArrayList<Uri> files,boolean confirm,Runnable onSend,Runnable onCancel){
  this.a=a;style=new BridgeStyle(a);dialog=new Dialog(a);
  dialog.requestWindowFeature(Window.FEATURE_NO_TITLE);
  panel=style.column();panel.setPadding(style.dp(22),style.dp(10),style.dp(22),style.dp(22));
  panel.setBackground(style.material(style.palette.raised,style.PAPER,28,true));
  View handle=new View(a);handle.setBackground(style.shape(style.ACCENT,4));
  LinearLayout.LayoutParams grip=new LinearLayout.LayoutParams(style.dp(38),style.dp(4));grip.gravity=Gravity.CENTER;grip.bottomMargin=style.dp(16);panel.addView(handle,grip);
  LinearLayout row=new LinearLayout(a);row.setGravity(Gravity.CENTER_VERTICAL);
  ImageView icon=new ImageView(a);icon.setImageDrawable(a.getApplicationInfo().loadIcon(a.getPackageManager()));
  row.addView(icon,style.dp(44),style.dp(44));
  LinearLayout heading=style.column();heading.setPadding(style.dp(12),0,0,0);row.addView(heading,new LinearLayout.LayoutParams(0,-2,1));
  style.text(heading,"Nexora",13,style.MUTED);
  title=style.text(heading,confirm?Lang.t("Отправить на ПК"):Lang.t("Передача на ПК"),21,style.INK);title.setPadding(0,0,0,0);
  panel.addView(row,new LinearLayout.LayoutParams(-1,-2));
  count=style.text(panel,Lang.t("Выбрано файлов: ")+files.size(),14,style.MUTED);
  ScrollView scroll=new ScrollView(a);scroll.setFillViewport(false);
  LinearLayout list=style.column();list.setPadding(style.dp(13),style.dp(6),style.dp(13),style.dp(8));list.setBackground(style.shape(style.BASE,18));scroll.addView(list);
  for(int i=0;i<Math.min(5,files.size());i++){
   TextView item=style.text(list,Upload.name(a,files.get(i)),14,style.INK);
   item.setMaxLines(2);item.setEllipsize(android.text.TextUtils.TruncateAt.END);
  }
  if(files.size()>5)style.text(list,Lang.t("Ещё ")+(files.size()-5),13,style.MUTED);
  LinearLayout.LayoutParams listParams=new LinearLayout.LayoutParams(-1,-2);listParams.topMargin=style.dp(7);listParams.bottomMargin=style.dp(12);panel.addView(scroll,listParams);
  // Cap the preview so progress/actions remain accessible in landscape.
  scroll.post(()->{int max=style.dp(116);if(scroll.getHeight()>max){scroll.getLayoutParams().height=max;scroll.requestLayout();}});
  transport=style.text(panel,confirm?Lang.t("Компьютер · Загрузки / PhoneBridge"):Lang.t("Подготовка"),14,style.ACCENT);
  transport.setTypeface(Typeface.create("sans-serif-medium",0));
  detail=style.text(panel,confirm?Lang.t("Файлы будут переданы напрямую на связанный компьютер."):Lang.t("Подготавливаю файл…"),14,style.MUTED);
  detail.setMaxLines(3);detail.setEllipsize(android.text.TextUtils.TruncateAt.END);
  progress=new ProgressBar(a,null,android.R.attr.progressBarStyleHorizontal);
  progress.setMax(100);progress.setIndeterminate(true);
  progress.setProgressTintList(ColorStateList.valueOf(style.ACCENT));progress.setIndeterminateTintList(ColorStateList.valueOf(style.ACCENT));
  progress.setProgressBackgroundTintList(ColorStateList.valueOf(style.SOFT));
  LinearLayout.LayoutParams bar=new LinearLayout.LayoutParams(-1,style.dp(10));bar.topMargin=style.dp(6);bar.bottomMargin=style.dp(8);
  panel.addView(progress,bar);progress.setVisibility(confirm?View.GONE:View.VISIBLE);
  send=style.action(panel,Lang.t("Отправить"),true,v->{dialog.dismiss();onSend.run();});
  send.setFilterTouchesWhenObscured(true);
  send.setVisibility(confirm?View.VISIBLE:View.GONE);
  cancel=style.action(panel,Lang.t("Отмена"),false,v->{if(confirm){dialog.dismiss();onCancel.run();}else{cancelButton();onCancel.run();}});
  dialog.setContentView(panel);dialog.setCancelable(confirm);
  if(confirm)dialog.setOnCancelListener(d->onCancel.run());
 }
 void cancelButton(){cancel.setEnabled(false);cancel.setText(Lang.t("Отменяю…"));}
 void show(){
  dialog.show();Window w=dialog.getWindow();if(w==null)return;
  w.setBackgroundDrawable(new ColorDrawable(Color.TRANSPARENT));w.setGravity(Gravity.BOTTOM);
  w.addFlags(WindowManager.LayoutParams.FLAG_DIM_BEHIND);w.setDimAmount(.46f);
  w.setLayout(Math.min(a.getResources().getDisplayMetrics().widthPixels-style.dp(16),style.dp(510)),-2);
  if(android.animation.ValueAnimator.areAnimatorsEnabled()){
   panel.setTranslationY(style.dp(55));panel.setAlpha(0f);panel.animate().translationY(0).alpha(1f).setDuration(360).setInterpolator(new DecelerateInterpolator(1.6f)).start();
  }
 }
 boolean isShowing(){return dialog.isShowing();}
 void dismiss(){dialog.dismiss();}
 void result(boolean success,String message){
  title.setText(success?Lang.t("Готово"):Lang.t("Передача завершена"));
  transport.setText(success?Lang.t("✓  Получено компьютером"):Lang.t("Не удалось передать"));
  transport.setTextColor(success?style.palette.success:style.palette.error);
  detail.setText(message);
  progress.setIndeterminate(false);progress.setProgress(success?100:0,true);
  progress.setProgressTintList(ColorStateList.valueOf(success?style.palette.success:style.palette.error));
  cancel.setEnabled(true);cancel.setText(Lang.t("Закрыть"));
  cancel.setOnClickListener(v->{dialog.dismiss();if(!(a instanceof Main))a.finish();});
  dialog.setCancelable(true);dialog.setOnCancelListener(d->{if(!(a instanceof Main))a.finish();});
  if(success)cancel.postDelayed(()->{if(dialog.isShowing()){dialog.dismiss();if(!(a instanceof Main))a.finish();}},1600);
 }
 void setMessage(String value){
  String channel=value.startsWith("Bluetooth")?"Bluetooth":value.startsWith("Wi-Fi")||value.startsWith(Lang.t("Подключение"))?"Wi-Fi":Lang.t("Подготовка");
  transport.setText(channel);detail.setText(value);
  Matcher m=Pattern.compile(" · (\\d{1,3})%$").matcher(value);
  if(m.find()){progress.setIndeterminate(false);progress.setProgress(Math.min(100,Integer.parseInt(m.group(1))),true);}
  else progress.setIndeterminate(true);
 }
}
