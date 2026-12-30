package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBluetoothMegabyte(t *testing.T) {
	for _, legacy := range []bool{false, true} {
		size, encoding := chunkBytes, base64.URLEncoding
		if legacy {
			size, encoding = 12288, base64.StdEncoding
		}
		s := handoffServer(t)
		id := strings.Repeat("a", 32)
		data := bytes.Repeat([]byte{0xff}, 1<<20)
		o := beginTestUpload(t, s, "test.bin", data, id)
		if !o.Bluetooth {
			t.Fatal("not Bluetooth")
		}
		s.mu.Lock()
		if s.uploadReply(s.upload)["ChunkBytes"] != "22528" {
			s.mu.Unlock()
			t.Fatal("negotiation")
		}
		if r := s.uploadChunkLocked(uploadChunk{ID: id, Data: encoding.EncodeToString(data[:chunkBytes+1])}); r["Status"] != "error" {
			s.mu.Unlock()
			t.Fatal(r)
		}
		count := 0
		for i := 0; i < len(data); i += size {
			end := min(len(data), i+size)
			chunk := uploadChunk{ID: id, Offset: int64(i), Data: encoding.EncodeToString(data[i:end])}
			b, _ := json.Marshal(chunk)
			if len(b)+1024+28 > 32768 {
				s.mu.Unlock()
				t.Fatal("frame too large")
			}
			r := s.uploadChunkLocked(chunk)
			if r["Status"] != "ok" || r["Offset"] != fmt.Sprint(end) {
				s.mu.Unlock()
				t.Fatal(r)
			}
			count++
		}
		result := s.finishBluetoothUploadLocked(id)
		s.mu.Unlock()
		actual, err := os.ReadFile(filepath.Join(s.uploadRoot, "test.bin"))
		if err != nil || !bytes.Equal(actual, data) || result["Status"] != "ok" || legacy && count != 86 || !legacy && count != 47 {
			t.Fatal(err, count, result)
		}
		t.Logf("1 MiB, %d bytes/block, %d confirmations, exact contents", size, count)
	}
}
func TestLANHintEndpointAndReplay(t *testing.T) {
	b := Beacon{Session: "phone", LAN: true, LANLocal: "192.168.1.1", LANPeer: "192.168.1.2", LanTicket: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 16))}
	for _, addr := range []string{"", "127.0.0.1", "8.8.8.8", "::1", "192.168.1.1"} {
		invalid := b
		invalid.LANPeer = addr
		if _, ok := takeLANHint(&invalid); ok {
			t.Fatal(addr)
		}
	}
	invalid := b
	invalid.LAN = false
	if _, ok := takeLANHint(&invalid); ok {
		t.Fatal("Bluetooth hint")
	}
	s := handoffServer(t)
	if s.dropHeartbeat(b)["LanEvents"] != "1" {
		t.Fatal("negotiation")
	}
	payload, ok := takeLANHint(&b)
	if !ok || len(payload.payload) != 16 {
		t.Fatal("bad hint")
	}
	if _, ok = takeLANHint(&b); ok {
		t.Fatal("replay")
	}
	conn, e := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(time.Second))
	payload.local, payload.peer = net.IPv4(127, 0, 0, 1), net.IPv4(127, 0, 0, 1)
	payload.send(conn.LocalAddr().(*net.UDPAddr).Port)
	buf := make([]byte, 64)
	n, _, e := conn.ReadFromUDP(buf)
	if e != nil || !bytes.Equal(buf[:n], payload.payload) {
		t.Fatal(n, e)
	}
	if lanRetry(0) >= time.Second || lanRetry(1) != time.Second || lanRetry(40) > 8*time.Second {
		t.Fatal("retry timing")
	}
}
