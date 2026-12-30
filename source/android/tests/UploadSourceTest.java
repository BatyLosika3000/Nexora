package local.phonebridge;
import java.io.*;
import java.nio.file.Files;
import java.security.MessageDigest;
import java.util.Arrays;

public final class UploadSourceTest {
 public static void main(String[] args)throws Exception{
  File root=Files.createTempDirectory("nexora-test").toFile();
  File file=new File(root,"file");
  byte[] bytes=new byte[(1<<20)+37];new java.util.Random(3).nextBytes(bytes);Files.write(file.toPath(),bytes);
  String digest=TransferProgress.hex(MessageDigest.getInstance("SHA-256").digest(bytes));
  for(long hint:new long[]{bytes.length,-1}){
   try(UploadSource prepared=UploadSource.prepare(root,new FileInputStream(file),hint,n->{})){
    if((prepared.staged==null)!=(hint>0)||!digest.equals(prepared.sha256)||prepared.size!=bytes.length)throw new AssertionError("prepare");
    for(int pass=0;pass<2;pass++)try(InputStream in=prepared.open()){
     byte[] copy=new byte[bytes.length];new DataInputStream(in).readFully(copy);
     if(in.read()!=-1||!Arrays.equals(copy,bytes))throw new AssertionError("contents");
    }
   }
   if(root.list().length!=1)throw new AssertionError("leaked temp");
  }
  try{
   UploadSource.prepare(root,new FileInputStream(file),-1,n->{if(n>0)throw new IOException("cancelled");});
   throw new AssertionError("cancel");
  }catch(IOException e){if(!"cancelled".equals(e.getMessage()))throw e;}
  try(UploadSource src=UploadSource.prepare(root,new FileInputStream(file),bytes.length,n->{})){
   Files.write(file.toPath(),new byte[0]);
   try{src.open();throw new AssertionError("changed file");}catch(IOException expected){}
  }
  try(UploadSource src=UploadSource.prepare(root,new FileInputStream(file),0,n->{})){
   try(InputStream in=src.open()){if(src.size!=0||in.read()!=-1)throw new AssertionError("empty");}
  }
  if(!file.delete()||!root.delete())throw new AssertionError("temporary file");
  System.out.println("Direct and staged source, repeat read, digest, cancellation, mutation and empty file OK");
 }
}
