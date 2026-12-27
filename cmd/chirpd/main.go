package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/dmsRosa6/Chirp/config"
	"github.com/dmsRosa6/Chirp/logging"
	"github.com/dmsRosa6/Chirp/node"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	cfg, err := config.Load("chirp.yaml")
	if err != nil {
		return err
	}

	if len(os.Args) > 1 {
		host, port, err := net.SplitHostPort(os.Args[1])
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

	return node.New(cfg, logger).Start(ctx)
}
