package local.phonebridge;

import android.graphics.*;
import android.os.*;
import android.util.Base64;
import org.json.*;
import java.util.*;
import java.util.concurrent.*;
import java.net.*;
import java.io.*;

// One foreground activity owns one worker. Never replay a command after loss.
final class RemoteLink implements Runnable {
  final RemoteApps screen;
  final String pairing = PairStore.get();
  final Handler main = new Handler(Looper.getMainLooper());
  final LinkedBlockingDeque<JSONObject> commands = new LinkedBlockingDeque<>(8);
  volatile boolean closed;
  volatile Socket socket,input;
  volatile int quality=1200;
  volatile long lastAction;
  final Semaphore wake=new Semaphore(0);
  Thread sender;
  RemoteWire controls;
  volatile ServerSocket listener;
  volatile Thread worker;
  RemoteWire wire;
  int rev;
  RemoteLink(RemoteApps a) {
    screen = a;
  }
  void post(Runnable task) {
    if(closed)return;
    main.post(() -> {
      if (!closed && screen.link == this)
        task.run();
    });
  }
  void start() {
    worker = new Thread(this, "Nexora-Remote");
    worker.start();
  }
  void stop() {
    closed = true;
    main.removeCallbacksAndMessages(null);
    commands.clear();
    close(socket);close(input);
    close(listener);
    Thread w = worker;
    if (w != null)
      w.interrupt();
  }
  void request(JSONObject q) {
    if(closed)return;
    lastAction=SystemClock.elapsedRealtime();
    try{q.put("Queued",lastAction);}catch(JSONException bad){return;}
    JSONObject prev=commands.peekLast();
    String op=q.optString("Op");
    if(prev!=null&&("move".equals(op)||"drag".equals(op))&&op.equals(prev.optString("Op")))commands.removeLastOccurrence(prev);
    if("up".equals(op)&&commands.remainingCapacity()==0)commands.clear();
    if(wake.availablePermits()==0)wake.release();
    if (!commands.offer(q)) {
      post(() -> screen.warn("busy"));
      return;
    }
  }
  static void close(Closeable c) {
    if (c != null)
      try {
        c.close();
      } catch (Exception ignore) {
      }
  }
  static JSONObject op(String name) throws JSONException {
    return new JSONObject().put("Op", name);
  }
  JSONObject mainLink(JSONObject cmd) throws Exception {
    if (closed || !pairing.equals(PairStore.get()) || !PairStore.valid(pairing))
      throw new IOException();
    JSONObject r = Link.exchange(pairing.split("[|]", -1), new JSONObject().put("Remote", cmd));
    if (r == null || !"remote".equals(r.optString("ID")))
      throw new IOException("version");
    if (r.has("Error"))
      throw new IOException(r.optString("Error"));
    return r;
  }
  void attach() throws Exception {
    if (!PairStore.valid(pairing))
      throw new IOException("pair");
    if (PairStore.lan() && !Personal.prefs.getBoolean("automatic", false))
      throw new IOException("automatic");
    String local = LanLink.localAddress();
    if (!LanLink.privateIP(local))
      throw new IOException("network");
    InetAddress host = InetAddress.getByName(local);
    ServerSocket server = new ServerSocket();
    listener = server;
    try {
      server.bind(new InetSocketAddress(host, 0), 3);
      if (closed)
        throw new IOException();
      JSONObject setup = mainLink(op("join").put("X",1).put("IP", local).put("Port", server.getLocalPort()));
      String expected = setup.getString("Host");
      if (!LanLink.privateIP(expected))
        throw new IOException("network");
      long end = SystemClock.elapsedRealtime() + 4200;
      while (!closed) {
        long left = end - SystemClock.elapsedRealtime();
        if (left <= 0)
          throw new IOException("network");
        server.setSoTimeout((int) left);
        Socket s = server.accept();
        if (!expected.equals(s.getInetAddress().getHostAddress())) {
          close(s);
          continue;
        }
        socket = s;
        if (closed) {
          close(s);
          break;
        }
        s.setSoTimeout(5000);
        s.setTcpNoDelay(true);
        byte[] secret =
            Base64.decode(setup.getString("Key"), Base64.URL_SAFE | Base64.NO_WRAP | Base64.NO_PADDING);
        wire = new RemoteWire(secret, Link.rng, s.getInputStream(), s.getOutputStream());
        Arrays.fill(secret, (byte) 0);
        if(!setup.has("InputKey"))throw new IOException("version");
        Socket control=server.accept();input=control;
        if(closed||!expected.equals(control.getInetAddress().getHostAddress()))throw new IOException("network");
        control.setSoTimeout(2400);control.setTcpNoDelay(true);
        byte[] ck=Base64.decode(setup.getString("InputKey"),Base64.URL_SAFE|Base64.NO_WRAP|Base64.NO_PADDING);
        controls=new RemoteWire(ck,Link.rng,control.getInputStream(),control.getOutputStream());
        Arrays.fill(ck,(byte)0);
        return;
      }
      throw new IOException();
    } finally {
      close(server);
      listener = null;
    }
  }
  JSONObject exchange(JSONObject cmd) throws Exception {
    if (closed || !pairing.equals(PairStore.get()))
      throw new IOException("pair");
    JSONObject packet = new JSONObject().put("Install", Personal.id).put("Remote", cmd);
    JSONObject r = new JSONObject(wire.round(packet.toString()));
    if (!"remote".equals(r.optString("ID")))
      throw new IOException();
    return r;
  }
  public void run() {
    try {
      int retries = 0;
      while (!closed) {
        try {
          attach();
          try{work();}finally{close(input);if(sender!=null){sender.interrupt();sender.join(500);sender=null;}}
          return;
        } catch (Exception e) {
          if (closed)
            return;
          String error = e.getMessage() == null ? "" : e.getMessage();
          close(socket);close(input);
          socket = null;
          wire = null;
          commands.clear();
          if (!pairing.equals(PairStore.get()))
            error = "pair";
          if (Arrays.asList("pair", "automatic", "denied", "version").contains(error)) {
            String reason = error;
            post(() -> screen.offline(reason, false));
            return;
          }
          boolean reconnect = rev > 0;
          if (reconnect)
            retries = 0;
          rev = 0;
          if (++retries > 2 || error.equals("network") && retries == 1 && !reconnect && !PairStore.lan()) {
              post(() -> screen.offline("network", false));
            return;
          }
          post(() -> screen.offline("retry", false));
          Thread.sleep(retries * 1150L);
        }
      }
    } catch (OutOfMemoryError lowMemory) {
      commands.clear();
      post(()->screen.offline("memory",false));
    } catch (InterruptedException stop) {
      Thread.currentThread().interrupt();
    } catch (Exception e) {
      if (!closed)
        post(() -> screen.offline("network", false));
    } finally {
      close(socket);close(input);
      close(listener);
      wire = null;
    }
  }
  void drive(Socket owner,RemoteWire stream){
    try{
      while(!closed&&!owner.isClosed()){
        JSONObject cmd=commands.take();
        if(!"up".equals(cmd.optString("Op"))&&SystemClock.elapsedRealtime()-cmd.optLong("Queued")>450)continue;
        JSONObject payload=new JSONObject(cmd.toString());payload.remove("Queued");
        if(!pairing.equals(PairStore.get()))throw new IOException();
        JSONObject packet=new JSONObject().put("Install",Personal.id).put("Remote",payload);
        JSONObject result=new JSONObject(stream.round(packet.toString()));
        if(!"1".equals(result.optString("OK")))post(()->{
          if("down".equals(payload.optString("Op"))||"drag".equals(payload.optString("Op")))screen.gestures.cancel();
          screen.warn("blocked");
        });
        if(wake.availablePermits()==0)wake.release();
      }
    }catch(Exception e){close(owner);}
  }
  void work() throws Exception {
    commands.clear();
    if (!"1".equals(exchange(op("desktop")).optString("OK"))) throw new IOException("version");
    final Socket owner=socket;final RemoteWire channel=controls;
    sender=new Thread(()->drive(owner,channel),"Nexora-Pointer");sender.start();
    int idle=0,pauses=0;
    long next=0;
    while(!closed){
      long now=SystemClock.elapsedRealtime();
      if(next>now)wake.tryAcquire(next-now,TimeUnit.MILLISECONDS);
      long start=SystemClock.elapsedRealtime();
      JSONObject r=exchange(op("frame").put("ID","delta1").put("Rev",1).put("X",quality).put("Y",1));
      int cx=r.optInt("CX",-1),cy=r.optInt("CY",-1);
      if(cx>=0&&cy>=0)post(()->screen.remotePointer(cx,cy,start));
      next=start+(idle>12&&start-lastAction>800?125:33);
      if("screenPaused".equals(r.optString("Error"))){
        commands.clear();if(pauses++==0)post(()->screen.offline("paused",false));
        Thread.sleep(pauses<4?45:350);continue;
      }
      if(r.has("Error"))throw new IOException("denied");
      pauses=0;
      if(r.has("Retry")){idle=0;next=SystemClock.elapsedRealtime()+16;continue;}
      if(r.has("Same")){idle++;continue;}
      boolean patch="Patch".equals(r.optString("Type"));
      int left=r.optInt("Left",-1),top=r.optInt("Top",-1);
      if(!patch&&!"Frame".equals(r.optString("Type")))throw new IOException("version");
      byte[] raw=Base64.decode(r.getString("Data"),Base64.NO_WRAP);
      BitmapFactory.Options opts=new BitmapFactory.Options();
      opts.inJustDecodeBounds=true;BitmapFactory.decodeByteArray(raw,0,raw.length,opts);
      if(opts.outWidth<1||opts.outHeight<1||opts.outWidth>1440||opts.outHeight>1440)throw new IOException();
      opts.inJustDecodeBounds=false;opts.inMutable=!patch;
      opts.inPreferredConfig=quality<=1200?Bitmap.Config.RGB_565:Bitmap.Config.ARGB_8888;
      Bitmap frame=BitmapFactory.decodeByteArray(raw,0,raw.length,opts);
      if(frame==null)throw new IOException();
      rev=1;idle=0;
      // Never retain an unbounded queue of decoded bitmaps behind a busy UI.
      CountDownLatch displayed=new CountDownLatch(1);
      main.post(()->{
        try{if(!closed&&screen.link==this){
          if(!patch)screen.receiveFrame(frame);
          else if(!screen.applyPatch(frame,left,top))close(socket);
        }}
        finally{displayed.countDown();}
      });
      while(!closed&&!displayed.await(250,TimeUnit.MILLISECONDS)){}
    }
  }
}
