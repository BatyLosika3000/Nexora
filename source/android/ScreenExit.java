package local.phonebridge;

import android.app.*;
import android.os.Build;
import java.text.DateFormat;
import java.util.Date;

// Only OS exit categories and timestamps. Do not collect logs, commands or frames.
final class ScreenExit {
 static String summary(Activity a,boolean en){
  String none=en?"No recent crash recorded by Android.":"Android не сохранил сведений о недавних сбоях.";
  if(Build.VERSION.SDK_INT<30)return en?"Requires Android 11 or later.":"Требуется Android 11 или новее.";
  try{return Api30.history(a,en,none);}catch(RuntimeException unavailable){return none;}
 }
 private static class Api30 {
  static String history(Activity a,boolean en,String none){
   ActivityManager am=a.getSystemService(ActivityManager.class);
   StringBuilder b=new StringBuilder();
   for(ApplicationExitInfo info:am.getHistoricalProcessExitReasons(a.getPackageName(),0,15)){
    if(!a.getPackageName().equals(info.getProcessName()))continue;
    String label;
    switch(info.getReason()){
     case ApplicationExitInfo.REASON_CRASH:label=en?"Application crash":"Ошибка приложения";break;
     case ApplicationExitInfo.REASON_CRASH_NATIVE:label=en?"Native crash":"Сбой нативного кода";break;
     case ApplicationExitInfo.REASON_ANR:label=en?"Not responding":"Приложение не отвечало";break;
     case ApplicationExitInfo.REASON_LOW_MEMORY:label=en?"Low memory":"Нехватка памяти";break;
     case ApplicationExitInfo.REASON_SIGNALED:label=(en?"Signal ":"Сигнал ")+info.getStatus();break;
     default:continue;
    }
    b.append(DateFormat.getDateTimeInstance(DateFormat.SHORT,DateFormat.MEDIUM).format(new Date(info.getTimestamp()))).append(" · ").append(label).append("\n");
   }
   return b.length()==0?none:b.toString();
  }
 }
}
