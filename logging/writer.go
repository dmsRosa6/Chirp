package logging

import (
	"bufio"
	"fmt"
)

func (l *Logger) runWriter() {
	defer close(l.writerDone)

	writer := bufio.NewWriter(l.options.Output)

	for msg := range l.writer {
		_, err := fmt.Fprintf(
			writer,
			"[%s] [%s] [%s] %s\n",
			msg.Timestamp.Format("2006-01-02 15:04:05.000"),
			msg.NodeID,
			msg.Level,
			msg.Text,
		)

		if err != nil {
			l.setWriterError(err)
		}
	}

	if err := writer.Flush(); err != nil {
		l.setWriterError(err)
	}

	if syncer, ok := l.options.Output.(interface{ Sync() error }); ok {
		if err := syncer.Sync(); err != nil {
			l.setWriterError(err)
		}
	}
}
