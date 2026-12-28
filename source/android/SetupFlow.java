package local.phonebridge;

// Each system screen is offered at most once per pass, even after a denial.
final class SetupFlow {
 static final int RUNTIME=1, NOTICES=2, OVERLAY=3, MIUI=4, WIFI=5, BLUETOOTH=6, SCAN=7, END=8;
 static int next(int step,boolean runtime,boolean notices,boolean overlay,boolean miui,boolean wifi,boolean bluetooth,boolean scan){
  boolean[] needed={false,runtime,notices,overlay,miui,wifi,bluetooth,scan};
  while(step<END&&!needed[step])step++;
  return step;
 }
}
