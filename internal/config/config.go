// Package config loads and validates awxlog configuration (see contracts/config.md).
package config

import (
	"sort"
	"time"
)

// Server types (data-model.md ServerConfig.type).
const (
	TypeAuto     = "auto"
	TypeAWX      = "awx"
	TypeAAP      = "aap"
	TypeAscender = "ascender"
)

// Defaults (data-model.md ServerConfig / globals).
const (
	DefaultTimeout     = 60 * time.Second
	DefaultRetries     = 5
	DefaultRetryWait   = time.Second
	DefaultConcurrency = 4
	DefaultOutputDir   = "."
)

// ServerConfig describes one AWX/AAP/Ascender instance (data-model.md ServerConfig).
type ServerConfig struct {
	Name               string        `mapstructure:"-"`
	URL                string        `mapstructure:"url"`
	Type               string        `mapstructure:"type"`
	APIPath            string        `mapstructure:"api_path"`
	Token              string        `mapstructure:"token"`
	TokenEnv           string        `mapstructure:"token_env"`
	TokenFile          string        `mapstructure:"token_file"`
	Username           string        `mapstructure:"username"`
	Password           string        `mapstructure:"password"`
	PasswordEnv        string        `mapstructure:"password_env"`
	CAFile             string        `mapstructure:"ca_file"`
	InsecureSkipVerify bool          `mapstructure:"insecure_skip_verify"`
	Proxy              string        `mapstructure:"proxy"`
	Timeout            time.Duration `mapstructure:"timeout"`
	Retries            *int          `mapstructure:"retries"`
	RetryWait          time.Duration `mapstructure:"retry_wait"`
	Enabled            *bool         `mapstructure:"enabled"`
}

// Config is the full, defaulted configuration.
type Config struct {
	OutputDir   string
	Concurrency int
	LogLevel    string
	Servers     map[string]*ServerConfig
	// File is the config file that was read ("" when none).
	File string
	// Warnings collected while loading (never contain secrets).
	Warnings []string
}

// applyDefaults fills unset fields with the documented defaults.
func (s *ServerConfig) applyDefaults() {
	if s.Type == "" {
		s.Type = TypeAuto
	}
	if s.Timeout <= 0 {
		s.Timeout = DefaultTimeout
	}
	if s.Retries == nil {
		r := DefaultRetries
		s.Retries = &r
	}
	if s.RetryWait <= 0 {
		s.RetryWait = DefaultRetryWait
	}
	if s.Enabled == nil {
		t := true
		s.Enabled = &t
	}
}

// IsEnabled reports whether the server takes part when no --server is given.
func (s *ServerConfig) IsEnabled() bool { return s.Enabled == nil || *s.Enabled }

// RetryCount returns the configured retry count.
func (s *ServerConfig) RetryCount() int {
	if s.Retries == nil {
		return DefaultRetries
	}
	return *s.Retries
}

// Names returns all configured server names, sorted.
func (c *Config) Names() []string {
	out := make([]string, 0, len(c.Servers))
	for n := range c.Servers {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// EnabledServers returns the enabled servers sorted by name.
func (c *Config) EnabledServers() []*ServerConfig {
	var out []*ServerConfig
	for _, n := range c.Names() {
		if s := c.Servers[n]; s.IsEnabled() {
			out = append(out, s)
		}
	}
	return out
}

// Select returns the named servers, or all enabled servers when names is empty.
func (c *Config) Select(names []string) ([]*ServerConfig, error) {
	if len(names) == 0 {
		return c.EnabledServers(), nil
	}
	seen := map[string]bool{}
	var out []*ServerConfig
	for _, n := range names {
		if seen[n] {
			continue
		}
		seen[n] = true
		s, ok := c.Servers[n]
		if !ok {
			return nil, &UnknownServerError{Name: n, Known: c.Names()}
		}
		out = append(out, s)
	}
	return out, nil
}

// UnknownServerError is returned by Select for an unconfigured name.
type UnknownServerError struct {
	Name  string
	Known []string
}

func (e *UnknownServerError) Error() string {
	return "unknown server \"" + e.Name + "\" (configured: " + joinOrNone(e.Known) + ")"
}

func joinOrNone(s []string) string {
	if len(s) == 0 {
		return "none"
	}
	out := s[0]
	for _, x := range s[1:] {
		out += ", " + x
	}
	return out
}
