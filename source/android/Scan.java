package local.phonebridge;
import android.app.Activity;
import android.os.Bundle;
import android.view.*;
import android.hardware.Camera;
import android.widget.Toast;
import com.google.zxing.*;
import com.google.zxing.common.HybridBinarizer;
import com.google.zxing.qrcode.QRCodeReader;

@SuppressWarnings("deprecation")
public class Scan extends Activity implements SurfaceHolder.Callback, Camera.PreviewCallback {
 Camera cam;
 boolean done;
 public void onCreate(Bundle b){BridgeStyle.applyTheme(this);super.onCreate(b);SurfaceView view=new SurfaceView(this);view.getHolder().addCallback(this);setContentView(view);}
 public void surfaceCreated(SurfaceHolder h){
 try{
 cam=Camera.open();Camera.Parameters p=cam.getParameters();
 if(p.getSupportedFocusModes().contains("continuous-picture"))p.setFocusMode("continuous-picture");
 cam.setParameters(p);cam.setDisplayOrientation(90);cam.setPreviewDisplay(h);cam.startPreview();cam.setOneShotPreviewCallback(this);
 }catch(Exception e){Toast.makeText(this,Lang.t("Камера недоступна"),1).show();finish();}
 }
 public void surfaceChanged(SurfaceHolder h,int f,int w,int x){}
 public void surfaceDestroyed(SurfaceHolder h){if(cam!=null){cam.release();cam=null;}}
 public void onPreviewFrame(byte[] data,Camera c){
 if(done||cam==null)return;
 try{
 Camera.Size s=c.getParameters().getPreviewSize();
 BinaryBitmap img=new BinaryBitmap(new HybridBinarizer(new PlanarYUVLuminanceSource(data,s.width,s.height,0,0,s.width,s.height,false)));
 String code=new QRCodeReader().decode(img).getText();
 boolean network=getIntent().getBooleanExtra("lan",false);
 if((network&&code.startsWith("PBL1|")&&PairStore.valid(code))||(!network&&code.matches("PBB2[|][A-Za-z0-9_-]{43}"))){
 String addr=getIntent().getStringExtra("mac");
 if(!network&&!android.bluetooth.BluetoothAdapter.checkBluetoothAddress(addr))return;
 Resume.disable(this);Relay.clearActions();
 try{PairStore.save(Personal.prefs,network?code:"PBB2|"+addr+"|"+code.substring(5));}catch(Exception e){done=true;Toast.makeText(this,Lang.t("Не удалось защитить ключ сопряжения. Попробуй снова."),1).show();finish();return;}
 done=true;Personal.prefs.edit().remove("setup88").putString("status","QR сохранён").apply();
 Relay.send(this,"","Nexora",Lang.t("Сопряжение"),Lang.t("Телефон подключён"));finish();return;
 }
 }catch(Exception ignored){}
 c.setOneShotPreviewCallback(this);
 }
}
