package broker

import (
	"bytes"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/state"
	"github.com/dmsRosa6/Chirp/wire"
)

const writeTimeout = 5 * time.Second

// Session is one client connection. Replies and pushed messages all go
// through one channel to one writer goroutine, so frames never interleave.
type Session struct {
	id     uint64
	addr   string
	broker *Broker
	conn   io.Writer

	state state.State // used only by the connection's read loop

	out        chan []byte
	done       chan struct{} // closed by Close
	writerDone chan struct{} // closed when the writer has exited
	closeOnce  sync.Once
	slow       atomic.Bool

	mu     sync.Mutex // guards subs and closed
	subs   map[string]*Subscription
	closed bool
}

// NewSession starts the writer goroutine, which owns w from now on and closes
// it on exit if it is an io.Closer.
func NewSession(b *Broker, w io.Writer, addr string) *Session {
	s := &Session{
		id:         b.nextID.Add(1),
		addr:       addr,
		broker:     b,
		conn:       w,
		out:        make(chan []byte, b.cfg.OutBuffer),
		done:       make(chan struct{}),
		writerDone: make(chan struct{}),
		subs:       make(map[string]*Subscription),
	}
	go s.writeLoop()
	return s
}

func (s *Session) Addr() string              { return s.addr }
func (s *Session) Broker() *Broker           { return s.broker }
func (s *Session) State() state.State        { return s.state }
func (s *Session) SetState(next state.State) { s.state = next }

// Wait blocks until the writer has exited. Call it after Close.
func (s *Session) Wait() { <-s.writerDone }

// Close removes the session's subscriptions and lets the writer flush what is
// already queued. It is safe to call more than once.
func (s *Session) Close() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		subs := s.subs
		s.subs = nil
		s.mu.Unlock()

		close(s.done)
		s.broker.detach(subs)
	})
}

// Reply helpers. An error means the session is gone and the read loop should
// stop.
func (s *Session) OK() error { return s.reply(wire.WriteOK) }

func (s *Session) Simple(str string) error {
	return s.reply(func(w io.Writer) error { return wire.WriteSimple(w, str) })
}

func (s *Session) Int(n int) error {
	return s.reply(func(w io.Writer) error { return wire.WriteInteger(w, n) })
}

func (s *Session) Bulk(str string) error {
	return s.reply(func(w io.Writer) error { return wire.WriteBulk(w, str) })
}

func (s *Session) Err(err error) error {
	return s.reply(func(w io.Writer) error { return wire.WriteError(w, chirperr.ToWire(err)) })
}

func (s *Session) reply(write func(io.Writer) error) error {
	var b bytes.Buffer
	if err := write(&b); err != nil {
		return err
	}
	if !s.push(b.Bytes()) {
		return chirperr.ErrSessionClosed
	}
	return nil
}

// push queues a frame without blocking. A full queue means the client is too
// slow, and it is disconnected at once, dropping what was queued.
func (s *Session) push(frame []byte) bool {
	select {
	case <-s.done:
		return false
	default:
	}

	select {
	case s.out <- frame:
		return true
	default:
		if s.slow.CompareAndSwap(false, true) {
			s.broker.cfg.Logger.Warn("disconnecting slow consumer " + s.addr)
			s.closeConn() // unblocks the writer and the reader
			s.Close()
		}
		return false
	}
}

func (s *Session) closeConn() {
	if c, ok := s.conn.(io.Closer); ok {
		c.Close()
	}
}

func (s *Session) addSub(sub *Subscription) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return chirperr.ErrSessionClosed
	}
	if _, ok := s.subs[sub.ID]; ok {
		return chirperr.ErrSubInUse
	}
	s.subs[sub.ID] = sub
	return nil
}

func (s *Session) takeSub(id string) (*Subscription, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	sub, ok := s.subs[id]
	delete(s.subs, id)
	return sub, ok
}

func (s *Session) writeLoop() {
	defer close(s.writerDone)
	defer s.closeConn()
	defer s.Close() // a failed write ends the session

	for {
		select {
		case frame := <-s.out:
			if !s.write(frame, time.Now().Add(writeTimeout)) {
				return
			}
		case <-s.done:
			s.flush()
			return
		}
	}
}

// flush writes what is queued, such as a final error, under one deadline.
func (s *Session) flush() {
	deadline := time.Now().Add(writeTimeout)
	for {
		select {
		case frame := <-s.out:
			if !s.write(frame, deadline) {
				return
			}
		default:
			return
		}
	}
}

func (s *Session) write(frame []byte, deadline time.Time) bool {
	if d, ok := s.conn.(interface{ SetWriteDeadline(time.Time) error }); ok {
		d.SetWriteDeadline(deadline)
	}
	_, err := s.conn.Write(frame)
	return err == nil
}
