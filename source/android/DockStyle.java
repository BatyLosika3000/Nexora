package local.phonebridge;

import android.content.SharedPreferences;
import org.json.JSONObject;

// One draft for the editor. Nothing is written before Save.
final class DockStyle {
 static final String KEY="dock10";
 static final String[] shapes={"Кольцо","Сегменты","Дуга","Полоска","Капсула","Точка","Скрыть"};
 static final String[] enShapes={"Ring","Segments","Arc","Line","Pill","Dot","Hidden"};
 static final String[] modes={"Ожидание","Уведомление","Список","Передача"};
 static final String[] enModes={"Idle","Notification","List","Transfer"};
 static String tr(String ru,String en){return Lang.english()?en:ru;}
 JSONObject values;
 DockStyle(String data){try{values=new JSONObject(data);}catch(Exception ex){values=new JSONObject();}}
 static DockStyle load(){
  SharedPreferences p=Personal.prefs;
  DockStyle s=new DockStyle(p.getString(KEY,"{}"));
  if(!p.contains(KEY)){
   s.set("enabled",p.getBoolean("camera_drop",true));s.set("y",p.getInt("camera_y",0));s.set("radius",p.getInt("camera_radius",0));
   s.set("theme",p.getString(BridgeStyle.THEME_KEY,"Smoke"));
  }
  return s;
 }
 void set(String key,Object value){try{values.put(key,value);}catch(Exception ignored){}}
 int n(String key,int def){return values.optInt(key,def);}
 boolean on(String key,boolean def){return values.optBoolean(key,def);}
 int scale(int mode){return Math.max(50,Math.min(140,n("size"+mode,100)));}
 int duration(int ms){return on("motion",true)?ms*100/Math.max(50,n("speed",100)):0;}
 Palette palette(){return new Palette(values.optString("theme","Orbit"));}
 int accent(){return Palette.opaque(n("accent",palette().accent));}
 int shape(){return n("shape",0);}
 int span(){return n("length",78);}
 float barHalf(float radius){return shape()==3||shape()==4?span()/2f:shape()==5?Math.max(2,n("stroke",26)/8f):radius;}
 void save(){values.remove("media");values.remove("size4");values.remove("size5");Personal.prefs.edit().putString(KEY,values.toString()).putBoolean("camera_drop",on("enabled",true)).apply();}
}
