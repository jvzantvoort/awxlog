package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/viper"
)

// DefaultPath returns $XDG_CONFIG_HOME/awxlog/config.yaml or ~/.config/awxlog/config.yaml.
func DefaultPath() string {
	if x := os.Getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "awxlog", "config.yaml")
	}
	if h, err := os.UserHomeDir(); err == nil {
		return filepath.Join(h, ".config", "awxlog", "config.yaml")
	}
	return "config.yaml"
}

// SetDefaults registers global defaults and env bindings on v.
// Only global keys are bound to AWXLOG_* (contracts/config.md).
func SetDefaults(v *viper.Viper) {
	v.SetDefault("output_dir", DefaultOutputDir)
	v.SetDefault("concurrency", DefaultConcurrency)
	v.SetDefault("log_level", "info")
	v.SetEnvPrefix("AWXLOG")
	for _, k := range []string{"output_dir", "concurrency", "log_level", "log_format", "config"} {
		_ = v.BindEnv(k)
	}
}

// Load reads the config file (path from v "config", or the default path) and
// returns a defaulted Config. A missing file is an error only when required.
func Load(v *viper.Viper, required bool) (*Config, error) {
	path := v.GetString("config")
	explicit := path != ""
	if !explicit {
		path = DefaultPath()
	}
	path = ExpandHome(path)
	cfg := &Config{Servers: map[string]*ServerConfig{}}

	if _, err := os.Stat(path); err == nil {
		v.SetConfigFile(path)
		v.SetConfigType("yaml")
		if err := v.ReadInConfig(); err != nil {
			return nil, fmt.Errorf("read config %s: %w", path, err)
		}
		cfg.File = path
	} else if explicit || required {
		return nil, fmt.Errorf("config file %s: %w", path, errNoConfig(err))
	}

	raw := map[string]*ServerConfig{}
	if err := v.UnmarshalKey("servers", &raw); err != nil {
		return nil, fmt.Errorf("parse servers: %w", err)
	}
	for name, s := range raw {
		if s == nil {
			s = &ServerConfig{}
		}
		s.Name = name
		s.applyDefaults()
		cfg.Servers[name] = s
	}
	cfg.OutputDir = ExpandHome(v.GetString("output_dir"))
	cfg.Concurrency = v.GetInt("concurrency")
	cfg.LogLevel = v.GetString("log_level")
	cfg.Warnings = append(cfg.Warnings, literalSecretWarnings(cfg.File, cfg.Servers)...)
	if required && len(cfg.Servers) == 0 {
		return nil, fmt.Errorf("config file %s defines no servers", path)
	}
	return cfg, nil
}

func errNoConfig(err error) error {
	if errors.Is(err, os.ErrNotExist) {
		return errors.New("not found (create it or pass --config; see docs/config.example.yaml)")
	}
	return err
}
