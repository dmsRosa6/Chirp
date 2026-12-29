package auth

import (
	"os"

	"go.yaml.in/yaml/v3"
)

type StoredUser struct {
	HashedPwd string `yaml:"hash_pwd"`
}
type StoredUsers struct {
	Users map[string]StoredUser `yaml:"users"`
}

func LoadUsers(filename string) (map[string]StoredUser, error) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var cfg StoredUsers
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, err
	}

	return cfg.Users, nil
}
