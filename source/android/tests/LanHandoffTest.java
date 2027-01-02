package local.phonebridge;

import java.net.*;
import java.util.concurrent.*;
import java.io.*;

public final class LanHandoffTest {
 public static void main(String[] args)throws Exception{
  ArrayBlockingQueue<Socket> waiting=new ArrayBlockingQueue<>(1);
  InetAddress local=InetAddress.getLoopbackAddress();
  try(ServerSocket server=new ServerSocket(0,1,local);
      Socket peer=new Socket(local,server.getLocalPort());
      Socket stale=server.accept();Socket discarded=new Socket();Socket recent=new Socket()){
   waiting.add(discarded);
   CountDownLatch reading=new CountDownLatch(1);
   stale.setSoTimeout(9000);
   FutureTask<Boolean> read=new FutureTask<>(()->{
    InputStream input=stale.getInputStream();
    reading.countDown();
    try{return input.read()<0;}catch(SocketException expected){return true;}
   });
   Thread worker=new Thread(read,"LAN-old-socket");worker.setDaemon(true);worker.start();
   if(!reading.await(2,TimeUnit.SECONDS))throw new AssertionError("reader");
   if(!LanLink.replaceAuthenticated(waiting,recent,stale)||!read.get(1,TimeUnit.SECONDS))
    throw new AssertionError("old peer still blocking");
   if(!discarded.isClosed()||!stale.isClosed()||recent.isClosed()||waiting.poll()!=recent||!waiting.isEmpty())
    throw new AssertionError("stale connection was retained");
  }
  System.out.println("LAN active read interrupted and replaced with the newest authenticated peer");
 }
}
