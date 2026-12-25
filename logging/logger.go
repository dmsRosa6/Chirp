package logging

import (
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type Options struct {
	NodeID        string
	Enabled       bool
	Level         Level
	QueueCapacity int
	Output        io.Writer
}

type Logger struct {
	options Options
	queue   chan Message
	done    chan struct{} // closed when the writer has finished

	mu     sync.RWMutex // guards closed and sends on queue
	closed bool

	dropped atomic.Uint64
	err     error // owned by the writer; read only after done is closed
}

func New(opts Options) *Logger {
	if opts.QueueCapacity <= 0 {
		opts.QueueCapacity = 1024
	}
	if opts.Output == nil {
		opts.Output = os.Stdout
	}

	l := &Logger{
		options: opts,
		queue:   make(chan Message, opts.QueueCapacity),
		done:    make(chan struct{}),
	}
	go l.runWriter()
	return l
}

func (l *Logger) Debug(message string) { l.log(Debug, message) }
func (l *Logger) Info(message string)  { l.log(Info, message) }
func (l *Logger) Warn(message string)  { l.log(Warn, message) }
func (l *Logger) Error(message string) { l.log(Error, message) }

func (l *Logger) log(level Level, text string) {
	if !l.options.Enabled || level < l.options.Level {
		return
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	if l.closed {
		return
	}

	msg := Message{
		NodeID:    l.options.NodeID,
		Timestamp: time.Now(),
		Level:     level,
		Text:      text,
	}

	// Errors wait for room. If the output stalls forever, they hang, and so
	// does Close (after which other log calls queue behind it).
	if level.IsCritical() {
		l.queue <- msg
		return
	}

	select {
	case l.queue <- msg:
	default:
		l.dropped.Add(1)
	}
}

// Dropped reports how many non-error messages were discarded.
func (l *Logger) Dropped() uint64 { return l.dropped.Load() }

// Close writes out everything queued and returns the first write error.
// It is safe to call more than once.
func (l *Logger) Close() error {
	l.mu.Lock()
	if !l.closed {
		l.closed = true
		close(l.queue)
	}
	l.mu.Unlock()

	<-l.done
	return l.err
}
