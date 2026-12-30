package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestAndroidDataPath(t *testing.T) {
	cp := os.Getenv("NEXORA_JAVA_CP")
	if cp == "" {
		t.Skip("set NEXORA_JAVA_CP to compiled Android and test classes")
	}
	s := handoffServer(t)
	id := generate()
	s.set(id)
	s.radio.heartbeat(Beacon{Session: "phone", Chunked: true, DropVersion: 1, UploadVersion: 1})
	data := make([]byte, 1<<20)
	for i := range data {
		data[i] = byte(i*37 + 255)
	}
	job, e := s.prepareDrop(DropOffer{Kind: "file", Size: int64(len(data)), Name: "download.bin"}, bytes.NewReader(data), true)
	if e != nil {
		t.Fatal(e)
	}
	defer s.finishDrop(job)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "java", "-cp", cp, "local.phonebridge.InteropProbe", id.Token, job.offer.ID)
	in, e := cmd.StdoutPipe()
	if e != nil {
		t.Fatal(e)
	}
	out, e := cmd.StdinPipe()
	if e != nil {
		t.Fatal(e)
	}
	var errs bytes.Buffer
	cmd.Stderr = &errs
	if e = cmd.Start(); e != nil {
		t.Fatal(e)
	}
	s.session(struct {
		io.Reader
		io.Writer
	}{in, out})
	out.Close()
	if e = cmd.Wait(); e != nil {
		t.Fatalf("%v %s", e, errs.String())
	}
	result, e := os.ReadFile(filepath.Join(s.uploadRoot, "roundtrip.bin"))
	if e != nil || !bytes.Equal(data, result) {
		t.Fatal("contents", e)
	}
	t.Log("1 MiB Go to JVM, 1 MiB JVM to Go, encrypted frames, one duplicated request, exact contents")
}
