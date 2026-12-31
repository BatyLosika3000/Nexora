package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestQuietNegotiation(t *testing.T) {
	s := handoffServer(t)
	s.set(generate())
	s.proximity.enabled = true
	s.wakeReady = true
	b := Beacon{Session: "phone", Eco: true, Proximity: true, WakeLinked: true, WakeTicket: "AAAAAAAAAAAAAAAAAAAAAA==", EventRadio: true}
	if s.dropHeartbeat(b)["Eco"] != "" {
		t.Fatal("unconfirmed GATT")
	}
	b.bleData = true
	if s.dropHeartbeat(b)["Eco"] != "1" {
		t.Fatal("GATT")
	}
	now := time.Now()
	s.radio.last = now.Add(-121 * time.Second)
	if !s.radio.fresh(now) || s.radio.fresh(now.Add(15*time.Second)) {
		t.Fatal("idle lease")
	}
	b = Beacon{Session: "test", LAN: true, Eco: true, LanTicket: b.WakeTicket, LANLocal: "192.168.245.1", LANPeer: "192.168.245.2"}
	if s.dropHeartbeat(b)["Eco"] != "1" || s.phoneState()["ble"] != false {
		t.Fatal("LAN")
	}
	b.LanTicket = ""
	if s.dropHeartbeat(b)["Eco"] != "" || s.radio.quiet {
		t.Fatal("LAN fallback")
	}
}
func TestGattRejectBadSequence(t *testing.T) {
	for _, item := range [][]byte{{0, 1, 5}, {0, 0}, make([]byte, 514)} {
		c := &bleStream{ctx: context.Background(), chunks: make(chan []byte, 1)}
		c.chunks <- item
		if _, e := c.Read(make([]byte, 10)); e == nil {
			t.Fatal("bad chunk")
		}
	}
}
func TestIconCacheAndReset(t *testing.T) {
	s := handoffServer(t)
	s.set(generate())
	var got Note
	s.send = func(n Note) { got = n }
	p := packet{IconKey: strings.Repeat("x", 36), Note: Note{App: "app", ID: strings.Repeat("a", 36), Icon: "badge"}}
	if s.process(p)["IconSaved"] != "1" {
		t.Fatal("no ack")
	}
	p.Icon = ""
	p.ID = strings.Repeat("b", 36)
	s.process(p)
	if got.Icon != "badge" {
		t.Fatal("not reused")
	}
	s.set(generate())
	p.ID = strings.Repeat("c", 36)
	s.process(p)
	if got.Icon != "" {
		t.Fatal("leaked cache")
	}
}
func TestBleJavaInterop(t *testing.T) {
	cp := os.Getenv("NEXORA_JAVA_CP")
	if cp == "" {
		t.Skip("Java test peer")
	}
	for _, mtu := range []int{23, 185, 517} {
		t.Run(fmt.Sprint(mtu), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			defer cancel()
			id := generate()
			s := handoffServer(t)
			s.set(id)
			s.proximity.enabled = true
			s.wakeReady = true
			count := 0
			s.send = func(n Note) {
				if n.Body == "Привет 📱" {
					count++
				}
			}
			cmd := exec.CommandContext(ctx, "java", "-cp", cp, "local.phonebridge.BleProbe", id.Token, fmt.Sprint(mtu))
			out, _ := cmd.StdoutPipe()
			in, _ := cmd.StdinPipe()
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			if e := cmd.Start(); e != nil {
				t.Fatal(e)
			}
			c := &bleStream{ctx: ctx, chunks: make(chan []byte, 64), send: func(line string) error {
				v, e := base64.StdEncoding.DecodeString(line[1:])
				if e != nil {
					return e
				}
				step := min(mtu-5, 180)
				for j, seq := 0, 0; j < len(v); j, seq = j+step, seq+1 {
					n := min(len(v)-j, step)
					frag := make([]byte, n+4)
					binary.BigEndian.PutUint16(frag, uint16(n+2))
					tag := uint16(seq)
					if j+n == len(v) {
						tag |= 32768
					}
					binary.BigEndian.PutUint16(frag[2:], tag)
					copy(frag[4:], v[j:j+n])
					if _, e := in.Write(frag); e != nil {
						return e
					}
				}
				return nil
			}}
			done := make(chan struct{})
			go func() { defer close(done); s.session(c) }()
			for {
				var n uint16
				if binary.Read(out, binary.BigEndian, &n) != nil {
					break
				}
				b := make([]byte, n)
				if _, e := io.ReadFull(out, b); e != nil {
					t.Fatal(e)
				}
				select {
				case c.chunks <- b:
				case <-ctx.Done():
					t.Fatal("timeout")
				}
			}
			in.Close()
			e := cmd.Wait()
			cancel()
			<-done
			if e != nil || count != 1 || s.phoneState()["percent"] != 72 || s.phoneState()["ble"] != true {
				t.Fatalf("interop %v %d %v %s", e, count, s.phoneState(), stderr.String())
			}
		})
	}
}
