package main

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"io"
	"net"
	"time"
)

// Authenticate before accepting a transfer socket; unauthenticated peers cannot
// block the transfer worker or prolong the initial handshake indefinitely.
func authenticateTransfer(ctx context.Context, c net.Conn, token string) bool {
	if len(token) != 64 || c.SetDeadline(time.Now().Add(4*time.Second)) != nil {
		return false
	}
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	if tc, ok := c.(*tls.Conn); ok {
		if tc.HandshakeContext(ctx) != nil {
			return false
		}
	}
	b := make([]byte, len(token))
	if _, e := io.ReadFull(c, b); e != nil {
		return false
	}
	return ctx.Err() == nil && subtle.ConstantTimeCompare(b, []byte(token)) == 1
}
