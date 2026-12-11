package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/BurntSushi/toml"
)

type Config struct {
	Server   string `toml:"server"`
	Username string `toml:"username"`
	Password string `toml:"password"`
}

func Path() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "mju", "config.toml"), nil
}

func Load() (Config, error) {
	var c Config
	path, err := Path()
	if err != nil {
		return c, err
	}
	if _, err := toml.DecodeFile(path, &c); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return c, fmt.Errorf("no config at %s; create it with server, username and password", path)
		}
		return c, fmt.Errorf("%s: %w", path, err)
	}
	if c.Server == "" || c.Username == "" {
		return c, fmt.Errorf("%s: server and username are required", path)
	}
	return c, nil
}
