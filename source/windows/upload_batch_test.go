package main

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUploadBatchKeepsPublisherAndNewTokens(t *testing.T) {
	s := handoffServer(t)
	batch := strings.Repeat("a", 32)
	old := strings.Repeat("b", 32)
	lease := strings.Repeat("c", 32)
	b := Beacon{Session: "phone", DropVersion: 1, UploadVersion: 1, DirectEnabled: true, DirectSafe: true, ReuseDirect: true, DirectID: old, DirectState: "ready", ActiveLease: lease, UploadBatch: batch}
	s.radio.heartbeat(b)
	stopped := make(chan struct{}, 2)
	j := &dropJob{offer: DropOffer{ID: old, DirectSSID: "DIRECT-12-PhoneBridge", DirectKey: strings.Repeat("d", 32), DirectLease: lease}, session: "phone", batch: batch}
	if !s.parkDirect(j, func() { stopped <- struct{}{} }, directIdleLimit) {
		t.Fatal("initial park")
	}
	var lastToken, lastPin string
	for i := 0; i < 4; i++ {
		data := []byte(fmt.Sprintf("test %d", i))
		id := strings.Repeat(fmt.Sprintf("%x", i+1), 32)
		name := fmt.Sprintf("%d.txt", i)
		digest := sha256.Sum256(data)
		s.mu.Lock()
		r := s.beginUploadLocked(uploadRequest{ID: id, Name: name, Size: int64(len(data)), SHA256: hex.EncodeToString(digest[:]), Session: "phone", BatchID: batch})
		s.mu.Unlock()
		if r["Status"] != "ready" {
			t.Fatal(r)
		}
		var o DropOffer
		if e := json.Unmarshal([]byte(r["Offer"]), &o); e != nil {
			t.Fatal(e)
		}
		if o.Bluetooth || o.DirectLease != lease || o.Token == lastToken || o.Pin == lastPin {
			t.Fatalf("bad reuse %+v", o)
		}
		lastToken, lastPin = o.Token, o.Pin
		cfg := &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(st tls.ConnectionState) error {
			p := sha256.Sum256(st.PeerCertificates[0].RawSubjectPublicKeyInfo)
			if hex.EncodeToString(p[:]) != o.Pin {
				return fmt.Errorf("pin")
			}
			return nil
		}}
		c, e := tls.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", o.Port), cfg)
		if e != nil {
			t.Fatal(e)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		var ack [1]byte
		c.Write([]byte(o.Token))
		if _, e = io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
			t.Fatal("token", e)
		}
		c.Write(data)
		if _, e = io.ReadFull(c, ack[:]); e != nil || ack[0] != 1 {
			t.Fatal("save", e)
		}
		c.Close()
		got, e := os.ReadFile(filepath.Join(s.uploadRoot, name))
		if e != nil || string(got) != string(data) {
			t.Fatal("file", e)
		}
		s.mu.Lock()
		if s.idleDirect == nil || s.idleDirect.id != id {
			t.Fatal("not parked before ACK")
		}
		b.DirectID = id
		r = s.dropHeartbeat(b)
		if r["DirectHoldBatch"] != "1" {
			t.Fatal("batch not held", r)
		}
		s.mu.Unlock()
		select {
		case <-stopped:
			t.Fatal("publisher stopped between files")
		default:
		}
	}
	if trace := s.diagnostics(); strings.Count(trace, "Принято по Wi-Fi Direct") != 4 {
		t.Fatal(trace)
	}
	s.mu.Lock()
	b.UploadBatch = ""
	r := s.dropHeartbeat(b)
	if r["DirectHoldBatch"] != "" || r["DirectHold"] == "" {
		t.Fatal(r)
	}
	if left := time.Until(s.idleDirect.until); left < 29*time.Second || left > 30*time.Second {
		t.Fatal(left)
	}
	s.discardIdleLocked()
	s.mu.Unlock()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("not stopped")
	}
}

func TestBatchHoldBounded(t *testing.T) {
	now := time.Now()
	d := idleDirect{batch: "batch", batchLimit: now.Add(5 * time.Minute), until: now.Add(directIdleLimit)}
	b := Beacon{UploadBatch: "batch"}
	if !d.refreshBatch(b, now.Add(time.Minute)) || !d.until.Equal(now.Add(90*time.Second)) {
		t.Fatal(d.until)
	}
	b.UploadBatch = "other"
	if d.refreshBatch(b, now.Add(2*time.Minute)) || d.batch != "" || !d.until.Equal(now.Add(150*time.Second)) {
		t.Fatal(d)
	}
}

func TestReceivedFileNotificationGroup(t *testing.T) {
	var history []Note
	var unread []*edgeEvent
	for i := 0; i < 4; i++ {
		n := receivedFileNote(history, "received-batch", fmt.Sprintf("%d.txt", i), int64(i))
		history = mergeNotification(history, n)
		unread = rememberEdgeEvent(unread, &edgeEvent{Note: n, persistent: true})
	}
	if len(history) != 1 || history[0].FileCount != 4 || len(unread) != 1 || edgeUnreadCount(unread) != 4 {
		t.Fatal(history, unread)
	}
	n := receivedFileNote(history, "received-other", "other.txt", 5)
	if n.FileCount != 1 {
		t.Fatal(n)
	}
}
