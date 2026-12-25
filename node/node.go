package node

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/dmsRosa6/Chirp/broker"
	"github.com/dmsRosa6/Chirp/config"
	"github.com/dmsRosa6/Chirp/logging"
	"github.com/dmsRosa6/Chirp/repl"
)

// Node listens for connections and gives each one a session. It owns no
// message routing; that is the broker's job.
type Node struct {
	cfg    *config.Config
	logger *logging.Logger
	broker *broker.Broker
}

func New(cfg *config.Config, logger *logging.Logger) *Node {
	return &Node{cfg: cfg, logger: logger, broker: broker.NewBroker(broker.Config{})}
}

// Start listens on the configured address and serves until ctx is cancelled.
func (n *Node) Start(ctx context.Context) error {
	addr := net.JoinHostPort(n.cfg.Server.Host, strconv.Itoa(n.cfg.Server.Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()

	return n.Serve(ln)
}

// Serve accepts connections on ln until it is closed. Before returning it
// closes every open connection and waits for their handlers to finish.
func (n *Node) Serve(ln net.Listener) error {
	n.logger.Info("chirp listening on " + ln.Addr().String())

	var (
		mu    sync.Mutex
		conns = make(map[net.Conn]struct{})
		wg    sync.WaitGroup
	)
	defer func() {
		mu.Lock()
		for conn := range conns {
			conn.Close()
		}
		mu.Unlock()
		wg.Wait()
	}()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			n.logger.Error("accept: " + err.Error())
			time.Sleep(100 * time.Millisecond) // don't spin on a persistent error
			continue
		}

		mu.Lock()
		conns[conn] = struct{}{}
		mu.Unlock()

		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				mu.Lock()
				delete(conns, conn)
				mu.Unlock()
			}()
			n.handleConn(conn)
		}()
	}
}

func (n *Node) handleConn(conn net.Conn) {
	// NewSession starts the writer goroutine, which owns conn from here on
	// and closes it when the session ends.
	s := broker.NewSession(n.broker, conn, conn.RemoteAddr().String())
	defer s.Close()

	if err := repl.Serve(s, bufio.NewReader(conn)); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
		n.logger.Warn(fmt.Sprintf("connection %s closed: %v", s.Addr(), err))
	}
}
