package server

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

	"github.com/dmsRosa6/Chirp/auth"
	"github.com/dmsRosa6/Chirp/broker"
	"github.com/dmsRosa6/Chirp/command"
	"github.com/dmsRosa6/Chirp/config"
	"github.com/dmsRosa6/Chirp/logging"
	"github.com/dmsRosa6/Chirp/session"
	"github.com/dmsRosa6/Chirp/wire"
)

// Server listens for connections and gives each one a session. It owns no
// message routing; that is the broker's job.
type Server struct {
	cfg      *config.Config
	logger   *logging.Logger
	broker   *broker.Broker
	commands *command.Dispatcher
}

// New fails if auth is on and the users file can't be loaded.
func New(cfg *config.Config, logger *logging.Logger) (*Server, error) {
	a, err := auth.New(cfg.Auth.Skip, cfg.Auth.UsersFilePath, logger)
	if err != nil {
		return nil, err
	}
	return &Server{
		cfg:      cfg,
		logger:   logger,
		broker:   broker.NewBroker(),
		commands: command.New(a),
	}, nil
}

// Start listens on the configured address and serves until ctx is cancelled.
func (srv *Server) Start(ctx context.Context) error {
	addr := net.JoinHostPort(srv.cfg.Server.Host, strconv.Itoa(srv.cfg.Server.Port))
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()

	stop := context.AfterFunc(ctx, func() { ln.Close() })
	defer stop()

	return srv.Serve(ln)
}

// Serve accepts connections on ln until it is closed. Before returning it
// closes every open connection and waits for their handlers to finish.
func (srv *Server) Serve(ln net.Listener) error {
	srv.logger.Info("chirp listening on " + ln.Addr().String())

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
			srv.logger.Error("accept: " + err.Error())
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
			srv.handleConn(conn)
		}()
	}
}

func (srv *Server) handleConn(conn net.Conn) {
	// session.New starts the writer goroutine, which owns conn from here on
	// and closes it when the session ends.
	s := session.New(srv.broker, conn, conn.RemoteAddr().String(), session.Config{Logger: srv.logger})
	defer s.Wait() // let queued replies go out
	defer s.Close()

	if err := srv.readLoop(s, bufio.NewReader(conn)); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, net.ErrClosed) {
		srv.logger.Warn(fmt.Sprintf("connection %s closed: %v", s.Addr(), err))
	}
}

// readLoop returns when the connection ends (io.EOF on a clean disconnect), a
// reply can't be queued, or a command fails fatally.
func (srv *Server) readLoop(s *session.Session, r *bufio.Reader) error {
	for {
		frame, err := wire.ReadCommand(r)
		if err != nil {
			if wire.IsProtocolError(err) {
				_ = s.Err(err)
			}
			return err
		}
		if err := srv.commands.Dispatch(s, frame); err != nil {
			return err
		}
	}
}
