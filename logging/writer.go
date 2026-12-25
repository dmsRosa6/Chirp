package logging

import (
	"bufio"
	"fmt"
	"os"
)

func (l *Logger) runWriter() {
	defer close(l.done)

	w := bufio.NewWriter(l.options.Output)

	for msg := range l.queue {
		_, err := fmt.Fprintf(w, "[%s] [%s] [%s] %s\n",
			msg.Timestamp.Format("2006-01-02 15:04:05.000"),
			msg.NodeID, msg.Level, msg.Text)
		l.keep(err)

		// Caught up, so make the output visible now.
		if len(l.queue) == 0 {
			l.keep(w.Flush())
		}
	}

	l.keep(w.Flush())

	// Sync fails on terminals and pipes, so skip the standard streams.
	if l.options.Output == os.Stdout || l.options.Output == os.Stderr {
		return
	}
	if s, ok := l.options.Output.(interface{ Sync() error }); ok {
		l.keep(s.Sync())
	}
}

func (l *Logger) keep(err error) {
	if l.err == nil {
		l.err = err
	}
}
