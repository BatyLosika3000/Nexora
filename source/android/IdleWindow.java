package local.phonebridge;
final class IdleWindow {
 static final long LIMIT_MS=30000;
 private long until=-1;
 boolean start(long now){if(until!=-1)return false;until=now+LIMIT_MS;return true;}
 boolean expired(long now){return until!=-1&&now>=until;}
 void reset(){until=-1;}
}
