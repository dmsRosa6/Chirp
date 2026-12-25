package logging

import "github.com/dmsRosa6/Chirp/data_structs"

func (l *Logger) runManager(capacity int) {
	defer close(l.managerDone)

	buffer, err := data_structs.NewRingBuffer[Message](capacity)
	if err != nil {
		l.setWriterError(err)
		close(l.writer)
		return
	}

	defer close(l.writer)

	for {
		// Give critical messages priority.
		select {
		case msg := <-l.critical:
			l.writer <- msg
			continue
		default:
		}

		if msg, ok := buffer.Peek(); ok {
			select {
			case critical := <-l.critical:
				l.writer <- critical

			case l.writer <- msg:
				buffer.Pop()

			case normal := <-l.normal:
				l.pushNormal(buffer, normal)

			case <-l.done:
				l.drain(buffer)
				return
			}

			continue
		}

		select {
		case msg := <-l.critical:
			l.writer <- msg

		case msg := <-l.normal:
			l.pushNormal(buffer, msg)

		case <-l.done:
			l.drain(buffer)
			return
		}
	}
}

func (l *Logger) pushNormal(
	buffer *data_structs.RingBuffer[Message],
	msg Message,
) {
	_, overwritten := buffer.Push(msg)

	if overwritten {
		l.dropped.Add(1)
	}
}

func (l *Logger) drain(buffer *data_structs.RingBuffer[Message]) {
	for {
		select {
		case msg := <-l.critical:
			l.writer <- msg
			continue
		default:
		}

		if msg, ok := buffer.Pop(); ok {
			l.writer <- msg
			continue
		}

		select {
		case msg := <-l.normal:
			l.pushNormal(buffer, msg)
		default:
			return
		}
	}
}

func (l *Logger) setWriterError(err error) {
	l.writerErrMu.Lock()
	defer l.writerErrMu.Unlock()

	if l.writerErr == nil {
		l.writerErr = err
	}
}
