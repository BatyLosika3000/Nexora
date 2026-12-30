package local.phonebridge;

import java.io.*;
import java.security.*;
import java.nio.channels.FileChannel;

// Keep the original open descriptor for full seekable assets only. Never
// seek outside provider slices. Pipes and virtual documents are staged once.
final class UploadSource implements Closeable {
 interface Observer { void check(long bytes)throws IOException; }
 final FileInputStream source;
 final File staged;
 final long size;
 final String sha256;

 private UploadSource(FileInputStream source,File staged,long size,byte[] digest){
  this.source=source;this.staged=staged;this.size=size;sha256=TransferProgress.hex(digest);
 }
 static boolean rewindable(FileInputStream stream,long declared){
  if(declared<=0)return false;
  try{
   FileChannel ch=stream.getChannel();
   if(ch.position()!=0||ch.size()!=declared)return false;
   ch.position(0);
   return true;
  }catch(IOException|UnsupportedOperationException e){return false;}
 }
 static UploadSource prepare(File cache,FileInputStream in,long fullSize,Observer observer)throws Exception{
  boolean keep=false;
  File temp=null;
  try{
   if(!rewindable(in,fullSize))temp=File.createTempFile("nexora-upload-",".tmp",cache);
   MessageDigest hash=MessageDigest.getInstance("SHA-256");
   byte[] buf=new byte[128<<10];
   long size=0,spaceAt=0;
   try(OutputStream out=temp==null?null:new FileOutputStream(temp)){
    for(;;){
     observer.check(size);
     int n=in.read(buf);
     if(n<0)break;
     if(n==0)continue;
     if(out!=null){
      if(size>=spaceAt){
       long free=temp.getUsableSpace();
       if(free<n)throw new IOException("space");
       spaceAt=size+Math.min(8L<<20,Math.max(n,free/2));
      }
      out.write(buf,0,n);
     }else if(n>fullSize-size)throw new IOException("source changed");
     hash.update(buf,0,n);size+=n;
    }
   }
   if(temp==null){
    if(fullSize!=size)throw new IOException("source changed");
    in.getChannel().position(0);
   }else in.close();
   UploadSource result=new UploadSource(temp==null?in:null,temp,size,hash.digest());
   keep=true;return result;
  }finally{
   if(!keep){
    try{in.close();}finally{if(temp!=null)temp.delete();}
   }
  }
 }
 InputStream open()throws IOException{
  if(staged!=null)return new FileInputStream(staged);
  FileChannel channel=source.getChannel();
  if(channel.size()!=size)throw new IOException("source changed");
  channel.position(0);
  // A retry reuses this very same descriptor, never reopens an arbitrary URI.
  return new FilterInputStream(source){
   long remaining=size;
   @Override public int read(byte[] b,int off,int len)throws IOException{
    if(len==0)return 0;
    if(remaining==0)return -1;
    int count=in.read(b,off,(int)Math.min(remaining,len));
    if(count<0)throw new EOFException("source changed");
    remaining-=count;return count;
   }
   @Override public int read()throws IOException{
    if(remaining==0)return -1;
    int r=in.read();if(r<0)throw new EOFException("source changed");remaining--;return r;
   }
   @Override public void close(){}
  };
 }
 @Override public void close()throws IOException{
  if(source!=null)source.close();
  if(staged!=null)staged.delete();
 }
}
