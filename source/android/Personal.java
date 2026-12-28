package local.phonebridge;
import android.app.Application;
import android.os.Build;
import android.content.SharedPreferences;
import java.util.UUID;
import org.json.JSONObject;

public final class Personal extends Application {
 static SharedPreferences prefs;
 static Personal app;
 static String id;
 public void onCreate(){
  super.onCreate();app=this;
  prefs=getSharedPreferences("pb",0);
  PairStore.init(prefs);
  id=prefs.getString("install","");
  if(id.isEmpty()){id=UUID.randomUUID().toString();prefs.edit().putString("install",id).apply();}

 }
 static byte[] identify(byte[] payload)throws Exception{
  return new JSONObject(new String(payload,"UTF-8")).put("Install",id).put("Model",Build.MODEL).toString().getBytes("UTF-8");
 }
}
