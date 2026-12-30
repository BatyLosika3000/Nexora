package local.phonebridge;
import android.app.job.*;
import android.content.*;
public final class UpdateJob extends JobService {
 static final int ID=71429;
 static void schedule(Context c,boolean on){
  JobScheduler scheduler=c.getSystemService(JobScheduler.class);
  if(scheduler==null)return;
  try{
   if(!on){scheduler.cancel(ID);return;}
   if(scheduler.getPendingJob(ID)==null)scheduler.schedule(new JobInfo.Builder(ID,new ComponentName(c,UpdateJob.class))
     .setRequiredNetworkType(JobInfo.NETWORK_TYPE_ANY).setPersisted(true).setPeriodic(AndroidUpdates.INTERVAL).build());
  }catch(RuntimeException ignored){}
 }
 volatile JobParameters running;
 public boolean onStartJob(JobParameters p){
  if(!AndroidUpdates.automatic())return false;
  running=p;
  boolean started=false;
  try{started=AndroidUpdates.check(getApplicationContext(),false,()->{
   if(running==p){running=null;jobFinished(p,false);}
  });}catch(RuntimeException|LinkageError e){AndroidUpdates.error(e);}
  if(!started)running=null;
  return started;
 }
 public boolean onStopJob(JobParameters p){running=null;return false;}
}
