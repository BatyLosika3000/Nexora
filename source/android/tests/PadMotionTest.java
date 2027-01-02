package local.phonebridge;
import java.util.ArrayList;
public class PadMotionTest{
 public static void main(String[] args){
  ArrayList<String> log=new ArrayList<>();
  PadMotion m=new PadMotion((op,x,y)->log.add(op));
  m.down(1,1,0);m.up(1,1,55);m.down(2,2,122);m.up(2,2,185);
  m.down(0,0,200);m.pair(4,4,36);m.liftPair(290);m.up(4,4,310);
  m.down(0,0,400);m.move(8,9,0);m.up(8,9,470);
  m.down(0,0,500);m.pair(0,0,40);m.move(0,-42,41);m.liftPair(560);m.up(0,0,580);
  m.down(0,0,600);m.pair(0,0,40);m.move(0,-2,62);m.liftPair(720);m.up(0,0,740);
  m.down(0,0,800);m.cancel();m.up(0,0,830);
  if(!log.toString().equals("[pending, down, up, click, right, move, wheelDown, wheelDown, zoom]"))throw new AssertionError(log);
  log.clear();
  m.down(3,3,1000);m.up(3,3,1070);m.down(4,4,1180);
  m.move(12,5,0);m.move(40,5,0);m.up(40,5,2100);
  if(!log.toString().equals("[pending, down, drag, drag, up]"))throw new AssertionError(log);
  log.clear();
  m.down(3,3,3000);m.up(3,3,3070);m.down(4,4,3180);m.cancel();m.cancel();
  if(!log.toString().equals("[pending, down, up]"))throw new AssertionError(log);
  log.clear();
  m.down(1,1,4000);m.up(1,1,4060);m.flush();m.flush();
  m.arm();m.down(4,4,5000);m.move(21,4,0);m.up(21,4,5600);
  if(!log.toString().equals("[pending, click, down, drag, up]"))throw new AssertionError(log);
  for(int w=420;w<=1300;w+=10){
   int side=PadMotion.sideWidth(w,360,16f/9,150,240);
   if(side>w/3||side<140||w-side<Math.min(640,w-150))throw new AssertionError(w);
  }
 }
}
