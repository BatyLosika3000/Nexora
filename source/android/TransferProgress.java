package local.phonebridge;

final class TransferProgress {
 static final int LEGACY=12288, MAX=22528;
 static boolean retry(int pass,String result){return pass==0&&"network".equals(result);}
 static int chunkBytes(int advertised) {
  return advertised>=MAX?MAX:LEGACY;
 }
 private int last=-1;
 private long lastTime;
 // Bound main-thread work independently of the size and cadence of socket reads.
 int sample(long bytes,long total,long now){
  int value=total<=0||bytes>=total?100:(int)Math.min(99,Math.max(0,bytes*100.0/total));
  if(value<=last||last>=0&&value<100&&now-lastTime<200)return -1;
  last=value;lastTime=now;return value;
 }
 static String hex(byte[] bytes){
  final String table="0123456789abcdef";
  char[] digits=new char[bytes.length*2];
  int index=0;
  for(byte b:bytes){digits[index++]=table.charAt((b&255)>>>4);digits[index++]=table.charAt(b&15);}
  return new String(digits);
 }
}
