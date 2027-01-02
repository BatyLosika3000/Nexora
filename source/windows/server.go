package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type Identity struct {
	Token, Install, Model string
	// Local-only, stored with the paired identity inside Windows DPAPI. Never accepted from a packet.
	RemoteTrust string `json:"remoteTrust,omitempty"`
	LAN         bool
}

func generate() Identity {
	b := make([]byte, 32)
	rand.Read(b)
	return Identity{Token: base64.RawURLEncoding.EncodeToString(b)}
}

type Note struct {
	ID, App, Title, Body string
	Kind                 string
	Source, Icon, Device string
	Time                 int64
	Reply                bool
	FileCount            int `json:"-"`
	received             *receivedPaths
}
type packet struct {
	Remote                                  *remoteRequest
	IconKey                                 string
	Commit                                  string
	Install, Model                          string
	Radio                                   *Beacon
	Media                                   *mediaSnapshot
	LinkShare                               string
	ClipboardID, ClipboardText              string
	Upload                                  *uploadRequest
	UploadChunk                             *uploadChunk
	UploadFinish, UploadQuery, UploadCancel string
	Fetch, FetchSession                     string
	Offset                                  int64
	Note
	IDs         []string
	InvalidIDs  []string
	ClosedIDs   []string
	CloseBatch  string
	Ack, Result string
}
type Server struct {
	remote              atomic.Pointer[remoteGrant]
	remoteRevokePending bool
	remoteSystem        func() remoteNative // initialized locally before serving
	remoteUpdates       chan struct{}       // coalesced, no UI calls from a session

	phoneNotify       func()
	lastPhone         phoneSnapshot
	icons             map[string]string
	lanMu             sync.Mutex
	lanCancel         context.CancelFunc
	lanHint           string
	lanChanged        chan struct{}
	lanDemand         chan struct{}
	lanWaiters        int // guarded by lanMu
	lanLink           *lanChannel
	media             mediaSnapshot
	mediaAt           time.Time
	mediaPending      mediaCommand
	mediaNotify       func(mediaSnapshot)
	wakeStage         string
	wakeReady         bool
	prewarmEnabled    bool
	wakeCh            chan struct{}
	lastDirectSession string
	idleDirect        *idleDirect
	trace             *wifiTrace
	uploadBatchTrace  *wifiTrace
	uploadTraceBatch  string
	save              func(Identity) bool
	pc                string

	radio           radio
	proximity       proximityState
	drop            *dropJob
	share           func(string)
	clipboard       func(string)
	photoReceived   func(string, string)
	clipIDs         []string
	upload          *uploadJob
	uploadResults   map[string]string
	uploadOrder     []string
	uploadRoot      string
	uploadAddresses func() (string, string)
	uploadDial      func(context.Context, string, string) (net.Conn, error)
	lanFileDial     func(context.Context, string) (net.Conn, error)
	uploadNotice    func(string, string, string)
	uploadProgress  func(string, bool)

	mu           sync.Mutex
	identity     Identity
	slots        map[string]*slot
	seen         map[string]bool
	invalid      map[string]bool
	invalidOrder []string
	ids          []string
	send         func(Note)
	notify       func(update)
	dismissNotes func(map[string]bool)
	closed       map[string]bool
	closeOrder   []string
}

func (s *Server) set(id Identity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.setLocked(id)
}

// Keep the durable pairing and its in-memory replacement atomic with local
// consent/revocation. A concurrent emergency stop must never restore old
// pairing credentials after a successful unpair.
func (s *Server) replacePairing(id Identity) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.save == nil || !s.save(id) {
		return false
	}
	s.setLocked(id)
	return true
}
func (s *Server) setLocked(id Identity) {
	s.stopRemote()
	if s.upload != nil {
		s.abortUploadLocked(s.upload, "cancelled")
	}
	s.clipIDs = nil
	s.uploadResults = nil
	s.uploadOrder = nil
	if s.drop != nil {
		select {
		case s.drop.result <- "cancelled":
		default:
		}
		s.drop = nil
	}
	s.discardIdleLocked()
	s.lastDirectSession = ""
	s.wakeReady = false
	s.icons = nil
	s.radio = radio{}
	s.publishPhone(phoneSnapshot{})
	s.media = mediaSnapshot{}
	s.mediaAt = time.Time{}
	s.mediaPending = mediaCommand{}
	s.proximity.reset()

	s.identity = id
	s.remoteRevokePending = false
	s.slots = map[string]*slot{}
	s.ids = nil
	s.seen = map[string]bool{}
	s.invalid = map[string]bool{}
	s.invalidOrder = nil
	s.closed = nil
	s.closeOrder = nil
}

// Caller holds Server.mu. The callback only queues work on the UI thread.
func (s *Server) publishPhone(next phoneSnapshot) {
	if next == s.lastPhone {
		return
	}
	s.lastPhone = next
	if s.phoneNotify != nil {
		s.phoneNotify()
	}
}
func (s *Server) process(p packet) map[string]string {
	s.expire()
	if p.ClipboardID != "" {
		return s.receiveClipboard(p.ClipboardID, p.ClipboardText)
	}
	if p.Upload != nil {
		return s.beginUploadLocked(*p.Upload)
	}
	if p.UploadChunk != nil {
		return s.uploadChunkLocked(*p.UploadChunk)
	}
	if p.UploadFinish != "" {
		return s.finishBluetoothUploadLocked(p.UploadFinish)
	}
	if p.UploadQuery != "" {
		return s.uploadStatusLocked(p.UploadQuery)
	}
	if p.UploadCancel != "" {
		if s.upload != nil && s.upload.id == p.UploadCancel {
			s.abortUploadLocked(s.upload, "cancelled")
		}
		return map[string]string{"ID": p.UploadCancel, "Status": "cancelled"}
	}
	if p.Commit != "" {
		if j := s.drop; j != nil && p.Commit == j.offer.ID && j.offer.Kind == "file" && time.Now().Before(j.expires) {
			s.trace.log(localText("Телефон проверил файл и запросил сохранение"))
			return map[string]string{"ID": p.Commit}
		}
		return map[string]string{"ID": "cancelled"}
	}
	if p.Fetch != "" {
		return s.readChunk(p)
	}
	for _, id := range p.InvalidIDs {
		if len(id) != 36 || s.invalid[id] {
			continue
		}
		s.invalid[id] = true
		s.invalidOrder = append(s.invalidOrder, id)
		if len(s.invalidOrder) > 256 {
			delete(s.invalid, s.invalidOrder[0])
			s.invalidOrder = s.invalidOrder[1:]
		}
		if x := s.slots[id]; x != nil && !x.claimed {
			delete(s.slots, id)
			s.status(id, localText("Уведомление изменилось или закрыто. Выбери новое сообщение"))
		}
	}
	closedAck := s.acceptDismissals(p)
	if p.Radio == nil && closedAck != "" {
		return map[string]string{"ID": "closed", "ClosedAck": closedAck}
	}
	if p.Radio != nil {
		if p.Media != nil {
			s.updateMedia(*p.Media)
		} else {
			s.updateMedia(mediaSnapshot{})
		}
		result := s.mediaReply(s.dropHeartbeat(*p.Radio))
		s.publishPhone(snapshotPhone(*p.Radio, true, s.wakeReady && p.Radio.bleData))
		if closedAck != "" {
			result["ClosedAck"] = closedAck
		}
		return result
	}
	ok := map[string]string{"Status": "ok"}
	if p.LinkShare != "" {
		if !validLink(p.LinkShare) {
			return nil
		}
		if s.share != nil {
			s.share(p.LinkShare)
		}
		return map[string]string{"ID": "share", "Status": "ok"}
	}
	if p.Ack != "" {
		if x := s.slots[p.Ack]; x != nil && x.claimed {
			delete(s.slots, p.Ack)
			msg := replyResult(p.Result)
			s.status(p.Ack, msg)
		}
	} else if p.IDs != nil {
		for _, id := range p.IDs {
			if x := s.slots[id]; x != nil && !x.claimed && x.text != "" {
				text := x.text
				x.text = ""
				x.claimed = true
				x.until = time.Now().Add(20 * time.Second)
				return map[string]string{"ID": id, "Text": text}
			}
		}
	} else {
		n := p.Note
		n.Device = p.Model
		if n.Kind != "call" {
			n.Kind = ""
		}
		if len(n.Source) != 36 {
			n.Source = ""
		}
		if len(n.Icon) > 16000 {
			n.Icon = ""
		}
		if len(n.ID) != 36 || n.App == "" || len(n.Body) > 8192 {
			return nil
		}
		if len(p.IconKey) == 36 {
			if n.Icon != "" {
				if s.icons == nil || len(s.icons) >= 64 {
					s.icons = make(map[string]string)
				}
				s.icons[p.IconKey] = n.Icon
			} else {
				n.Icon = s.icons[p.IconKey]
			}
			ok["ID"] = n.ID
			if n.Icon != "" {
				ok["IconSaved"] = "1"
			}
		}
		if s.closed[n.ID] {
			return ok
		}
		if !s.seen[n.ID] {
			s.seen[n.ID] = true
			s.ids = append(s.ids, n.ID)
			if len(s.ids) > 256 {
				delete(s.seen, s.ids[0])
				s.ids = s.ids[1:]
			}
			if n.Source != "" {
				for old, x := range s.slots {
					if x.source == n.Source && !x.claimed {
						delete(s.slots, old)
						s.status(old, localText("Уведомление обновилось"))
					}
				}
			}
			if n.Reply && s.invalid[n.ID] {
				n.Reply = false
			}
			if n.Reply {
				if len(s.slots) < 128 {
					s.slots[n.ID] = &slot{until: time.Now().Add(5 * time.Minute), source: n.Source}
				} else {
					n.Reply = false
				}
			}
			s.send(n)
		}
	}
	return ok
}
func aead(id Identity) cipher.AEAD {
	key, err := base64.RawURLEncoding.DecodeString(id.Token)
	if err != nil {
		panic(err)
	}
	b, err := aes.NewCipher(key)
	if err != nil {
		panic(err)
	}
	g, err := cipher.NewGCM(b)
	if err != nil {
		panic(err)
	}
	return g
}

// Each transaction binds both encrypted frames to a fresh server challenge.
// The response additionally authenticates the request nonce.
func (s *Server) session(c io.ReadWriter) {
	s.mu.Lock()
	id := s.identity
	s.mu.Unlock()
	network := false
	if _, ok := c.(*lanChannel); ok {
		network = true
	}
	if id.LAN != network {
		return
	}
	serveFrames(c, id, func(p packet) map[string]string {
		s.mu.Lock()
		if id.Token != s.identity.Token || id.LAN != s.identity.LAN || !s.authorize(p) {
			s.mu.Unlock()
			return nil
		}
		if a, ok := c.(interface{ markAuthenticated() }); ok && (!network || p.Radio != nil) {
			a.markAuthenticated()
		}
		if p.Radio != nil {
			_, p.Radio.bleData = c.(*bleStream)
			p.Radio.LAN = network
			p.Radio.LANPeer = ""
			if ch, ok := c.(*lanChannel); ok {
				if addr, ok := ch.LocalAddr().(*net.TCPAddr); ok {
					p.Radio.LANLocal = addr.IP.String()
				}
				if addr, ok := ch.RemoteAddr().(*net.TCPAddr); ok {
					p.Radio.LANPeer = addr.IP.String()
				}
			}
			if network {
				p.Radio.Chunked = false
				p.Radio.Proximity = false
				p.Radio.WakeLinked = false
				p.Radio.DirectEnabled = false
				p.Radio.DirectSafe = false
			}
		}
		if p.Remote != nil {
			current := s.identity
			s.mu.Unlock()
			g := s.remoteForRequest(current, p.Install, p.Remote.Op)
			peer := ""
			if channel, ok := c.(*lanChannel); ok {
				if addr, ok := channel.RemoteAddr().(*net.TCPAddr); ok {
					peer = addr.IP.String()
				}
			}
			return g.handshake(current, p.Install, peer, *p.Remote)
		}
		result := s.process(p)
		if result != nil && s.pc != "" {
			result["PC"] = s.pc
		}
		s.mu.Unlock()
		return result
	})
}

// Both transports share the frame limits, fresh challenges and authenticated replies.
func serveFrames(c io.ReadWriter, id Identity, handle func(packet) map[string]string) {
	serveBoundedFrames(c, id, handle, 32768)
}
func serveBoundedFrames(c io.ReadWriter, id Identity, handle func(packet) map[string]string, maxReply int) {
	g := aead(id)
	for {
		challenge := make([]byte, 32)
		rand.Read(challenge)
		if _, err := c.Write(challenge); err != nil {
			return
		}
		var size uint32
		if binary.Read(c, binary.BigEndian, &size) != nil || size < 28 || size > 32768 {
			return
		}
		frame := make([]byte, size)
		if _, err := io.ReadFull(c, frame); err != nil {
			return
		}
		plain, err := g.Open(nil, frame[:12], frame[12:], append([]byte{1}, challenge...))
		if err != nil {
			return
		}
		var p packet
		if json.Unmarshal(plain, &p) != nil {
			return
		}
		result := handle(p)
		if result == nil {
			return
		}
		data, _ := json.Marshal(result)
		// A single RFCOMM write carries the length, nonce and ciphertext.
		prefix := make([]byte, 16, 16+len(data)+g.Overhead())
		nonce := prefix[4:]
		if _, err := rand.Read(nonce); err != nil {
			return
		}
		out := g.Seal(prefix, nonce, data, append(append([]byte{2}, challenge...), frame[:12]...))
		if len(out)-4 > maxReply {
			return
		}
		binary.BigEndian.PutUint32(out, uint32(len(out)-4))
		if n, err := c.Write(out); err != nil || n != len(out) {
			return
		}
	}
}
