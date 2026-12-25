package logging

import (
	"io"
	"os"
	"sync"
	"sync/atomic"
	"time"
)

type Options struct {
	NodeID               string
	Enabled              bool
	Level                Level
	NormalQueueCapacity  int
	NormalBufferCapacity int
	CriticalCapacity     int
	WriterQueueCapacity  int
	Output               io.Writer
}

type Logger struct {
	normal   chan Message
	critical chan Message
	writer   chan Message

	done        chan struct{}
	managerDone chan struct{}
	writerDone  chan struct{}

	mu     sync.RWMutex
	closed bool

	dropped atomic.Uint64

	writerErrMu sync.Mutex
	writerErr   error

	options Options
}

func New(opts Options) *Logger {
	if opts.NormalQueueCapacity <= 0 {
		opts.NormalQueueCapacity = 256
	}

	if opts.NormalBufferCapacity <= 0 {
		opts.NormalBufferCapacity = 1024
	}

	if opts.CriticalCapacity <= 0 {
		opts.CriticalCapacity = 64
	}

	if opts.WriterQueueCapacity <= 0 {
		opts.WriterQueueCapacity = 256
	}

	if opts.Output == nil {
		opts.Output = os.Stdout
	}

	l := &Logger{
		normal:      make(chan Message, opts.NormalQueueCapacity),
		critical:    make(chan Message, opts.CriticalCapacity),
		writer:      make(chan Message, opts.WriterQueueCapacity),
		done:        make(chan struct{}),
		managerDone: make(chan struct{}),
		writerDone:  make(chan struct{}),
		options:     opts,
	}

	go l.runWriter()
	go l.runManager(opts.NormalBufferCapacity)

	return l
}

func (l *Logger) Debug(message string) {
	l.log(Debug, message)
}

func (l *Logger) Info(message string) {
	l.log(Info, message)
}

func (l *Logger) Warn(message string) {
	l.log(Warn, message)
}

func (l *Logger) Error(message string) {
	l.log(Error, message)
}

func (l *Logger) log(level Level, text string) {
	if !l.options.Enabled || level < l.options.Level {
		return
	}

	msg := Message{
		NodeID:    l.options.NodeID,
		Timestamp: time.Now(),
		Level:     level,
		Text:      text,
	}

	l.mu.RLock()
	defer l.mu.RUnlock()

	if l.closed {
		return
	}

	if level.IsCritical() {
		// Critical messages apply backpressure instead of being dropped.
		select {
		case l.critical <- msg:
		case <-l.done:
		}

		return
	}

	// Normal messages are allowed to drop when the queue is full.
	select {
	case l.normal <- msg:
	default:
		l.dropped.Add(1)
	}
}

func (l *Logger) Dropped() uint64 {
	return l.dropped.Load()
}

func (l *Logger) Close() error {
	l.mu.Lock()

	if l.closed {
		l.mu.Unlock()
		<-l.writerDone
		return l.getWriterError()
	}

	l.closed = true
	close(l.done)

	l.mu.Unlock()

	<-l.managerDone
	<-l.writerDone

	return l.getWriterError()
}

func (l *Logger) getWriterError() error {
	l.writerErrMu.Lock()
	defer l.writerErrMu.Unlock()

	return l.writerErr
}
