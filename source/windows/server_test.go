package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"
)

func TestBluetoothFrames(t *testing.T) {
	id := generate()
	var count int
	s := &Server{send: func(n Note) {
		count++
		if n.Body != "Привет 👋" {
			t.Error("body")
		}
	}}
	s.set(id)
	left, right := net.Pipe()
	defer right.Close()
	right.SetDeadline(time.Now().Add(4 * time.Second))
	go func() { defer left.Close(); s.session(left) }()
	exchange := testControlPeer(t, id, right)
	note := Note{ID: "11111111-2222-3333-4444-555555555555", App: "Chat", Body: "Привет 👋", Reply: true}
	exchange(note, 1)
	exchange(note, 2)
	if count != 1 {
		t.Fatal("duplicate")
	}
	data, _ := json.Marshal(map[string]string{"ID": note.ID, "Text": "Ответ 🔒"})
	s.enqueue(base64.StdEncoding.EncodeToString(data))
	query := map[string][]string{"IDs": {note.ID}}
	if exchange(query, 3)["Text"] != "Ответ 🔒" {
		t.Fatal("reply")
	}
	if exchange(query, 4)["Text"] != "" {
		t.Fatal("repeat")
	}
	exchange(map[string]string{"Ack": note.ID, "Result": "ok"}, 5)
	if len(s.slots) != 0 {
		t.Fatal("ack")
	}
	s.set(generate())
	ch := make([]byte, 32)
	io.ReadFull(right, ch)
	n := make([]byte, 12)
	n[0] = 6
	f := aead(id).Seal(n, n, []byte("{}"), append([]byte{1}, ch...))
	binary.Write(right, binary.BigEndian, uint32(len(f)))
	right.Write(f)
	if _, e := right.Read(ch); e != io.EOF {
		t.Fatal("old session not closed", e)
	}
}

func testControlPeer(t *testing.T, id Identity, right net.Conn) func(any, byte) map[string]string {
	t.Helper()
	g := aead(id)
	exchange := func(msg any, nonceByte byte) map[string]string {
		ch := make([]byte, 32)
		if _, e := io.ReadFull(right, ch); e != nil {
			t.Fatal(e)
		}
		b, _ := json.Marshal(msg)
		n := make([]byte, 12)
		n[0] = nonceByte
		frame := g.Seal(n, n, b, append([]byte{1}, ch...))
		binary.Write(right, binary.BigEndian, uint32(len(frame)))
		right.Write(frame)
		var size uint32
		if e := binary.Read(right, binary.BigEndian, &size); e != nil {
			t.Fatal(e)
		}
		buf := make([]byte, size)
		io.ReadFull(right, buf)
		plain, e := g.Open(nil, buf[:12], buf[12:], append(append([]byte{2}, ch...), n...))
		if e != nil {
			t.Fatal(e)
		}
		var result map[string]string
		if json.Unmarshal(plain, &result) != nil {
			t.Fatal("decode")
		}
		return result
	}

	return exchange
}
