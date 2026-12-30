package local.phonebridge;
import android.content.*;
import android.net.Uri;
import android.database.*;
import android.os.ParcelFileDescriptor;
import android.provider.OpenableColumns;
import java.io.*;

// Only one verified, private APK can be handed to the system installer.
public final class UpdateFile extends ContentProvider{
 static final String TYPE="application/vnd.android.package-archive";
 static File target(Context c){return new File(c.getCacheDir(),"nexora-update.apk");}
 static Uri location(String digest){return Uri.parse("content://local.phonebridge.updates/"+digest+"/Nexora.apk");}
 public boolean onCreate(){return true;}
 private File checked(Uri uri){
  String sha=getContext().getSharedPreferences("pb",0).getString("apk_ready","");
  if(sha.length()!=64||!location(sha).equals(uri))throw new SecurityException();
  return target(getContext());
 }
 public String getType(Uri uri){checked(uri);return TYPE;}
 public ParcelFileDescriptor openFile(Uri uri,String mode)throws FileNotFoundException{
  if(!"r".equals(mode))throw new FileNotFoundException();
  return ParcelFileDescriptor.open(checked(uri),ParcelFileDescriptor.MODE_READ_ONLY);
 }
 public Cursor query(Uri uri,String[] names,String sel,String[] args,String order){
  File f=checked(uri);
  if(names==null)names=new String[]{OpenableColumns.DISPLAY_NAME,OpenableColumns.SIZE};
  MatrixCursor m=new MatrixCursor(names);MatrixCursor.RowBuilder row=m.newRow();
  for(String col:names){
   if(OpenableColumns.SIZE.equals(col))row.add(f.length());
   else if(OpenableColumns.DISPLAY_NAME.equals(col))row.add("Nexora.apk");
   else row.add(null);
  }
  return m;
 }
 public int update(Uri u,ContentValues v,String s,String[] a){throw new UnsupportedOperationException();}
 public int delete(Uri u,String s,String[] a){throw new UnsupportedOperationException();}
 public Uri insert(Uri u,ContentValues v){throw new UnsupportedOperationException();}
}
