package local.phonebridge;
public final class TransferProgressTest {
 public static void main(String[] args){
  if(!TransferProgress.retry(0,"network")||TransferProgress.retry(1,"network"))throw new AssertionError("bounded retry");
  for(String status:new String[]{"ok","cancelled","storage","integrity","pending","unknown",""})
   if(TransferProgress.retry(0,status))throw new AssertionError("unexpected retry "+status);
  if(TransferProgress.chunkBytes(0)!=12288||TransferProgress.chunkBytes(22528)!=22528||TransferProgress.chunkBytes(Integer.MAX_VALUE)!=22528)throw new AssertionError();
  if(!TransferProgress.hex(new byte[]{0,1,16,-128,-1}).equals("00011080ff"))throw new AssertionError();
  for(long interval:new long[]{0,1,200}){
   TransferProgress p=new TransferProgress();
   int last=-1,count=0;
   for(int i=1;i<=65536;i++){
    int next=p.sample(16384L*i,1L<<30,i*interval);
    if(next>=0){if(next<=last)throw new AssertionError();last=next;count++;}
   }
   if(last!=100||count>101||interval==0&&count!=2)throw new AssertionError();
   System.out.println("1 GiB / 65536 reads at "+interval+" ms: "+count+" UI updates");
  }
  if(new TransferProgress().sample(0,0,1)!=100)throw new AssertionError();
 }
}
