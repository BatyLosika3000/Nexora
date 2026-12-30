package local.phonebridge;
import java.io.*;
import java.util.Base64;
import java.util.Arrays;
import java.security.*;
import javax.crypto.spec.SecretKeySpec;

// A JVM peer on stdio for TestAndroidDataPath. Frames use the production
// ControlFrame. Only the small JSON fixtures are specific to this probe.
public final class InteropProbe {
 final DataInputStream in=new DataInputStream(System.in);
 final DataOutputStream out=new DataOutputStream(System.out);
 final SecureRandom rng=new SecureRandom();
 final SecretKeySpec key;
 InteropProbe(String token){key=new SecretKeySpec(Base64.getUrlDecoder().decode(token),"AES");}
 String request(String json)throws Exception{
  return new String(ControlFrame.exchange(key,rng,json.getBytes("UTF-8"),in,out),"UTF-8");
 }
 static String get(String reply,String field){
  String pattern="\""+field+"\":\"";
  int i=reply.indexOf(pattern);
  if(i<0)throw new AssertionError("missing "+field);
  int from=i+pattern.length();return reply.substring(from,reply.indexOf('"',from));
 }
 void run(String id)throws Exception{
  byte[] full=new byte[1<<20];
  for(int n=0;n<full.length;n++)full[n]=(byte)(n*37+255);
  int received=0,frames=0;
  while(received<full.length){
   String reply=request("{\"Fetch\":\""+id+"\",\"FetchSession\":\"phone\",\"Offset\":"+received+"}");
   if(!get(reply,"ID").equals(id))throw new AssertionError("download id");
   byte[] block=Base64.getDecoder().decode(get(reply,"Bytes"));
   if(block.length==0||!Arrays.equals(block,Arrays.copyOfRange(full,received,received+block.length)))throw new AssertionError("download contents");
   received+=block.length;frames++;
  }
  if(received!=full.length||frames!=47)throw new AssertionError("download count");
  String response=request("{\"Radio\":{\"Session\":\"phone\",\"DropVersion\":1,\"UploadVersion\":1,\"DropAck\":\""+id+"\",\"DropResult\":\"ok\",\"Chunked\":true}}");
  if(!id.equals(get(response,"DropAcked")))throw new AssertionError("ack");
  String hash=TransferProgress.hex(MessageDigest.getInstance("SHA-256").digest(full));
  String job="11111111111111111111111111111111";
  response=request("{\"Upload\":{\"ID\":\""+job+"\",\"Session\":\"phone\",\"Name\":\"roundtrip.bin\",\"Size\":"+full.length+",\"SHA256\":\""+hash+"\"}}");
  int size=TransferProgress.chunkBytes(Integer.parseInt(get(response,"ChunkBytes")));
  int sent=0;frames=0;
  while(sent<full.length){
   int end=Math.min(sent+size,full.length);
   String b64=Base64.getUrlEncoder().encodeToString(Arrays.copyOfRange(full,sent,end));
   String msg="{\"UploadChunk\":{\"ID\":\""+job+"\",\"Data\":\""+b64+"\",\"Offset\":"+sent+"}}";
   response=request(msg);
   if(Integer.parseInt(get(response,"Offset"))!=end)throw new AssertionError("offset");
   if(sent==0&&!response.equals(request(msg)))throw new AssertionError("retry");
   sent=end;frames++;
  }
  response=request("{\"UploadFinish\":\""+job+"\"}");
  if(!"ok".equals(get(response,"Status"))||frames!=47)throw new AssertionError("finish");
 }
 public static void main(String[] args)throws Exception{new InteropProbe(args[0]).run(args[1]);}
}
