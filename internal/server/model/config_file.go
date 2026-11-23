package model

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// configPath is $XDG_CONFIG_HOME/tlsinv/config.yaml or its ~/.config default.
func configPath() (string, error) {
	if directory := os.Getenv("XDG_CONFIG_HOME"); directory != "" {
		return filepath.Join(directory, "tlsinv", "config.yaml"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".config", "tlsinv", "config.yaml"), nil
}

func LoadConfig() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}

	config := &Config{path: path}
	configYAML, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return config, nil
	}
	if err != nil {
		return nil, err
	}

	if err := yaml.Unmarshal(configYAML, config); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	return config, nil
}

func (config *Config) Save() error {
	configYAML, err := yaml.Marshal(config)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(config.path), 0o700); err != nil {
		return err
	}

	temporary := config.path + ".tmp"
	if err := os.WriteFile(temporary, configYAML, 0o600); err != nil {
		return err
	}

	return os.Rename(temporary, config.path)
}

func (config *Config) Path() string { return config.path }
