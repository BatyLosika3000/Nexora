package main

import (
 "bytes"
 "image/jpeg"
 "os"
 "testing"
 "time"

 "golang.org/x/sys/windows"
)

// Explicit local, read-only smoke test. Use a disposable Paint drawing;
// capture only the foreground window, hold frames in RAM and never log image
// data, file paths or titles. Requires the matching module and an unlocked PC.
func TestWindowCaptureLive(t *testing.T) {
 if os.Getenv("NEXORA_WINDOW_CAPTURE_CHECK")!="1" {t.Skip("requires explicit opt-in on a Windows desktop")}
 sys:=newWinRemote(new(Server))
 if sys==nil||!sys.unlocked(){t.Fatal("matching DLL and a normal interactive desktop required")}
 t.Log("Bring a disposable Paint drawing to the foreground within five seconds.")
 time.Sleep(5*time.Second)
 rows,err:=sys.home(); if err!=nil{t.Fatal(err)}
 var target remoteTarget
 for _,row:=range rows {if row.Kind=="window"&&row.Active&&row.ref!="explorer"&&row.ref!="browser"{target=row;break}}
 if target.ID==""{t.Fatal("no eligible foreground test window")}
 const token="explicit-local-capture-probe"
 defer sys.stopPicture(target,token)
 deadline:=time.Now().Add(8*time.Second)
 for {
  data,e:=sys.readPicture(target,token)
  if e!=nil&&e.Error()=="frame_pending"&&time.Now().Before(deadline){time.Sleep(80*time.Millisecond);continue}
  if e!=nil{t.Fatal(e)}
  dim,e:=jpeg.DecodeConfig(bytes.NewReader(data));if e!=nil||dim.Width<1||dim.Width>900||dim.Height<1||dim.Height>960{t.Fatalf("invalid frame: %v",e)}
  break
 }
 if e:=windows.SetEvent(sys.revoke);e!=nil{t.Fatal(e)}
 if data,e:=sys.readPicture(target,token);e==nil||len(data)!=0{t.Fatal("revoked capture returned pixels")}
}
