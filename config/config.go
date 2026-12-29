package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/dmsRosa6/Chirp/logging"
	"go.yaml.in/yaml/v3"
)

type LogLevel string

const (
	LogLevelDebug LogLevel = "debug"
	LogLevelInfo  LogLevel = "info"
	LogLevelWarn  LogLevel = "warn"
	LogLevelError LogLevel = "error"
)

type Config struct {
	Environment string `yaml:"environment"`
	Server      Server `yaml:"server"`
	Auth        Auth   `yaml:"auth"`
	Node        Node   `yaml:"node"`
}

type Server struct {
	Host string `yaml:"host"`
	Port int    `yaml:"port"`
}

type Auth struct {
	Skip          bool   `yaml:"skip"`
	UsersFilePath string `yaml:"users_file"`
}

type Node struct {
	ID         string   `yaml:"id"`
	LogsActive bool     `yaml:"logs_active"`
	LogsLevel  LogLevel `yaml:"logs_level"`
}

func Defaults() *Config {
	return &Config{
		Environment: "development",
		Server: Server{
			Port: 8080,
		},
		Auth: Auth{
			Skip:          false,
			UsersFilePath: "users.yaml",
		},
		Node: Node{
			ID:         "default",
			LogsActive: true,
			LogsLevel:  LogLevelInfo,
		},
	}
}

// Load reads the config at path on top of the defaults. A missing or empty
// file means "use the defaults"; an unreadable or invalid one is an error.
func Load(path string) (*Config, error) {
	cfg := Defaults()

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading config: %w", err)
	}

	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)

	if err := decoder.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("decoding config: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("validating config: %w", err)
	}

	return cfg, nil
}

func (c *Config) Validate() error {
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}

	if c.Node.ID == "" {
		return fmt.Errorf("node ID cannot be empty")
	}

	if _, err := logging.ParseLevel(string(c.Node.LogsLevel)); err != nil {
		return err
	}

	return nil
}
