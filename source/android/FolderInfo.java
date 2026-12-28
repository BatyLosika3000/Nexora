package local.phonebridge;

import android.content.*;
import android.database.*;
import android.net.Uri;
import android.os.Environment;
import android.provider.DocumentsContract;
import java.io.File;

// A descriptor for this one directory. Never serves file bytes or lists children.
public final class FolderInfo extends ContentProvider {
 static final String AUTHORITY="local.phonebridge.folder";
 static String path(){
  return new File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS),"PhoneBridge").getAbsolutePath();
 }
 static Uri location(){return new Uri.Builder().scheme("content").authority(AUTHORITY).path(path()).build();}
 public boolean onCreate(){return true;}
 public String getType(Uri uri){return location().equals(uri)?DocumentsContract.Document.MIME_TYPE_DIR:null;}
 public Cursor query(Uri uri,String[] columns,String selection,String[] args,String order){
  if(!location().equals(uri))throw new IllegalArgumentException("Unknown directory");
  if(columns==null)columns=new String[]{"_display_name","_data","mime_type","_size","relative_path"};
  MatrixCursor cursor=new MatrixCursor(columns,1);
  MatrixCursor.RowBuilder row=cursor.newRow();
  for(String col:columns){
   if("_data".equals(col))row.add(path());
   else if("_display_name".equals(col))row.add("PhoneBridge");
   else if("mime_type".equals(col))row.add(getType(uri));
   else if("relative_path".equals(col))row.add("Download/");
   else if("_id".equals(col))row.add(1);
   else row.add(null);
  }
  return cursor;
 }
 public Uri insert(Uri u,ContentValues v){throw new UnsupportedOperationException();}
 public int update(Uri u,ContentValues v,String s,String[] a){throw new UnsupportedOperationException();}
 public int delete(Uri u,String s,String[] a){throw new UnsupportedOperationException();}
}
