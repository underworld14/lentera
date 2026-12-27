package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Config is what lentera login saves: the address of the app and the CLI
// token. The file is readable only by its owner because the token signs in
// as the learner.
type Config struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

// errNoLogin tells the learner to sign in first.
var errNoLogin = errors.New("you are not signed in. Run lentera login first")

// ConfigPath is the file of the saved config. LENTERA_CONFIG changes it.
func ConfigPath() (string, error) {
	if path := os.Getenv("LENTERA_CONFIG"); path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("find the config folder: %w", err)
	}
	return filepath.Join(dir, "lentera", "config.json"), nil
}

func loadConfig() (Config, error) {
	path, err := ConfigPath()
	if err != nil {
		return Config{}, err
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return Config{}, errNoLogin
	}
	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}
	if cfg.URL == "" || cfg.Token == "" {
		return Config{}, errNoLogin
	}
	return cfg, nil
}

func saveConfig(cfg Config) (string, error) {
	path, err := ConfigPath()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", fmt.Errorf("make the config folder: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return "", err
	}
	// Write a new file and rename it, so a file with looser permissions
	// from an older version does not keep its mode.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".config-*.json")
	if err != nil {
		return "", fmt.Errorf("write the config: %w", err)
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return "", fmt.Errorf("write the config: %w", err)
	}
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return "", fmt.Errorf("write the config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("write the config: %w", err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return "", fmt.Errorf("write the config: %w", err)
	}
	return path, nil
}
