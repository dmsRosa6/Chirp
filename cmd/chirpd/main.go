package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/dmsRosa6/Chirp/config"
	"github.com/dmsRosa6/Chirp/logging"
	"github.com/dmsRosa6/Chirp/server"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	path := flag.String("config", "chirp.yaml", "config file")
	flag.Parse()

	cfg, err := config.Load(*path)
	if err != nil {
		return err
	}

	// An optional host:port argument overrides the file.
	if flag.NArg() > 0 {
		host, port, err := net.SplitHostPort(flag.Arg(0))
		if err != nil {
			return err
		}
		cfg.Server.Host = host
		if cfg.Server.Port, err = strconv.Atoi(port); err != nil {
			return err
		}
		if err := cfg.Validate(); err != nil {
			return err
		}
	}

	level, err := logging.ParseLevel(string(cfg.Node.LogsLevel))
	if err != nil {
		return err
	}
	logger := logging.New(logging.Options{
		NodeID:  cfg.Node.ID,
		Enabled: cfg.Node.LogsActive,
		Level:   level,
	})
	defer logger.Close()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv, err := server.New(cfg, logger)
	if err != nil {
		return err
	}
	return srv.Start(ctx)
}
