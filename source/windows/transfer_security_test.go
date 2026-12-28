package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestTransferAuth(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, tc := range []struct {
		value string
		want  bool
	}{{token, true}, {strings.Repeat("b", 64), false}} {
		a, b := net.Pipe()
		go func() { defer b.Close(); b.Write([]byte(tc.value)) }()
		if got := authenticateTransfer(context.Background(), a, token); got != tc.want {
			t.Fatal(got, tc.want)
		}
		a.Close()
	}
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if authenticateTransfer(ctx, a, token) || time.Since(start) > time.Second {
		t.Fatal("cancel did not interrupt auth")
	}
}
