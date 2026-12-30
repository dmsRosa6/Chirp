// Package session handles the outgoing side of one client connection.
package session

import (
	"bytes"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dmsRosa6/Chirp/broker"
	"github.com/dmsRosa6/Chirp/chirperr"
	"github.com/dmsRosa6/Chirp/state"
	"github.com/dmsRosa6/Chirp/wire"
)

const writeTimeout = 5 * time.Second

// DefaultOutBuffer is how many frames may wait to be written to one session
// before it counts as a slow consumer.
const DefaultOutBuffer = 255

// Logger is what a session logs to. *logging.Logger satisfies it.
type Logger interface {
	Warn(message string)
}

type nopLogger struct{}

func (nopLogger) Warn(string) {}

// Config tunes a session. The zero value is usable.
type Config struct {
	OutBuffer int
	Logger    Logger // nil means no logging
}

// Session is one client connection. Replies and pushed messages all go
// through one channel to one writer goroutine, so frames never interleave.
type Session struct {
	id     uint64
	addr   string
	broker *broker.Broker
	logger Logger
	conn   io.Writer

	state state.State // used only by the connection's read loop

	out        chan []byte
	done       chan struct{} // closed by Close
	writerDone chan struct{} // closed when the writer has exited
	closeOnce  sync.Once
	slow       atomic.Bool
}

// New registers a session with the broker and starts its writer goroutine,
// which owns w from now on and closes it on exit if it is an io.Closer.
func New(b *broker.Broker, w io.Writer, addr string, cfg Config) *Session {
	if cfg.OutBuffer <= 0 {
		cfg.OutBuffer = DefaultOutBuffer
	}
	if cfg.Logger == nil {
		cfg.Logger = nopLogger{}
	}
	s := &Session{
		id:         b.NextID(),
		addr:       addr,
		broker:     b,
		logger:     cfg.Logger,
		conn:       w,
		out:        make(chan []byte, cfg.OutBuffer),
		done:       make(chan struct{}),
		writerDone: make(chan struct{}),
	}
	b.Register(s)
	go s.writeLoop()
	return s
}

// ID implements broker.Subscriber.
func (s *Session) ID() uint64 { return s.id }

// Deliver implements broker.Subscriber. It queues the message without blocking.
func (s *Session) Deliver(subID string, msg broker.Message) {
	var b bytes.Buffer
	// Writing to a bytes.Buffer cannot fail.
	_ = wire.WritePushMessage(&b, subID, msg.Topic, msg.ID.String(), msg.Body)
	s.push(b.Bytes())
}

func (s *Session) Addr() string              { return s.addr }
func (s *Session) Broker() *broker.Broker    { return s.broker }
func (s *Session) State() state.State        { return s.state }
func (s *Session) SetState(next state.State) { s.state = next }

// Wait blocks until the writer has exited. Call it after Close.
func (s *Session) Wait() { <-s.writerDone }

// Close detaches from the broker and lets the writer flush what is already
// queued. It is safe to call more than once.
func (s *Session) Close() {
	s.closeOnce.Do(func() {
		close(s.done)
		s.broker.Detach(s)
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
			s.logger.Warn("disconnecting slow consumer " + s.addr)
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
