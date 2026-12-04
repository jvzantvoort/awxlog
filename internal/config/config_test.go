package config

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/spf13/viper"
)

func newViper() *viper.Viper {
	v := viper.NewWithOptions(viper.KeyDelimiter("::"))
	SetDefaults(v)
	return v
}

func writeConfig(t *testing.T, body string, mode os.FileMode) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return p
}

func load(t *testing.T, body string, mode os.FileMode) (*Config, error) {
	t.Helper()
	v := newViper()
	v.Set("config", writeConfig(t, body, mode))
	return Load(v, true)
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := load(t, `
servers:
  awx.prod:
    url: https://awx.example
    token_env: X
`, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	s := cfg.Servers["awx.prod"]
	if s == nil {
		t.Fatalf("server with a dot in its name not loaded: %v", cfg.Names())
	}
	if s.Type != TypeAuto || s.Timeout != DefaultTimeout || s.RetryCount() != DefaultRetries || !s.IsEnabled() {
		t.Errorf("defaults not applied: %+v", s)
	}
	if cfg.Concurrency != DefaultConcurrency || cfg.OutputDir != "." {
		t.Errorf("global defaults: %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestValidateRules(t *testing.T) {
	neg := -1
	cases := []struct {
		name  string
		s     ServerConfig
		field string
	}{
		{"bad name", ServerConfig{Name: "a/b", URL: "https://x", TokenEnv: "T"}, "name"},
		{"no url", ServerConfig{Name: "a", TokenEnv: "T"}, "url"},
		{"relative url", ServerConfig{Name: "a", URL: "awx.local", TokenEnv: "T"}, "url"},
		{"bad type", ServerConfig{Name: "a", URL: "https://x", Type: "tower", TokenEnv: "T"}, "type"},
		{"neg retries", ServerConfig{Name: "a", URL: "https://x", TokenEnv: "T", Retries: &neg}, "retries"},
		{"no auth", ServerConfig{Name: "a", URL: "https://x"}, "auth"},
		{"both auth", ServerConfig{Name: "a", URL: "https://x", Token: "t", Username: "u", Password: "p"}, "auth"},
		{"user no pw", ServerConfig{Name: "a", URL: "https://x", Username: "u"}, "password"},
		{"bad api path", ServerConfig{Name: "a", URL: "https://x", TokenEnv: "T", APIPath: "api/v2"}, "api_path"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.s.applyDefaults()
			if c.name == "bad type" {
				c.s.Type = "tower"
			}
			_, err := c.s.Validate()
			var fe *FieldError
			if !errors.As(err, &fe) {
				t.Fatalf("want FieldError, got %v", err)
			}
			if !strings.Contains(err.Error(), c.field) || !strings.Contains(err.Error(), `server "`) {
				t.Errorf("error %q should name server and field %q", err, c.field)
			}
		})
	}
}

func TestPlainHTTPWarns(t *testing.T) {
	s := ServerConfig{Name: "a", URL: "http://x", TokenEnv: "T"}
	s.applyDefaults()
	ws, err := s.Validate()
	if err != nil || len(ws) != 1 {
		t.Fatalf("want 1 warning, got %v %v", ws, err)
	}
}

func TestSecretPrecedence(t *testing.T) {
	dir := t.TempDir()
	tf := filepath.Join(dir, "tok")
	_ = os.WriteFile(tf, []byte("from-file\n"), 0o600)
	t.Setenv("AWXLOG_TEST_TOKEN", "from-env")

	s := ServerConfig{Name: "a", Token: "literal", TokenFile: tf, TokenEnv: "AWXLOG_TEST_TOKEN"}
	if c, _ := s.Credentials(); c.Token != "from-env" {
		t.Errorf("env should win, got %q", c.Token)
	}
	s.TokenEnv = ""
	if c, _ := s.Credentials(); c.Token != "from-file" {
		t.Errorf("file should win over literal, got %q", c.Token)
	}
	s.TokenFile = ""
	if c, _ := s.Credentials(); c.Token != "literal" {
		t.Errorf("literal, got %q", c.Token)
	}
	s = ServerConfig{Name: "a", TokenEnv: "AWXLOG_TEST_UNSET_X"}
	if _, err := s.Credentials(); err == nil || strings.Contains(err.Error(), "from-env") {
		t.Errorf("unset env must error without leaking: %v", err)
	}
	t.Setenv("AWXLOG_TEST_PW", "pw")
	s = ServerConfig{Name: "a", Username: "u", PasswordEnv: "AWXLOG_TEST_PW"}
	if c, _ := s.Credentials(); c.Username != "u" || c.Password != "pw" {
		t.Errorf("basic creds: %+v", c)
	}
}

func TestLiteralSecretPermissionWarning(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits do not apply on Windows")
	}
	body := "servers:\n  a:\n    url: https://x\n    token: secret\n"
	cfg, err := load(t, body, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Warnings) != 1 || strings.Contains(cfg.Warnings[0], "secret\n") {
		t.Errorf("want one permission warning, got %v", cfg.Warnings)
	}
	cfg, _ = load(t, body, 0o600)
	if len(cfg.Warnings) != 0 {
		t.Errorf("0600 must not warn: %v", cfg.Warnings)
	}
}

func TestSelect(t *testing.T) {
	f := false
	cfg := &Config{Servers: map[string]*ServerConfig{
		"b": {Name: "b"}, "a": {Name: "a"}, "old": {Name: "old", Enabled: &f},
	}}
	all, _ := cfg.Select(nil)
	if len(all) != 2 || all[0].Name != "a" {
		t.Errorf("enabled servers sorted: %v", all)
	}
	got, err := cfg.Select([]string{"old"})
	if err != nil || len(got) != 1 {
		t.Errorf("disabled server selectable by name: %v %v", got, err)
	}
	var ue *UnknownServerError
	if _, err := cfg.Select([]string{"nope"}); !errors.As(err, &ue) {
		t.Errorf("want UnknownServerError, got %v", err)
	}
}

func TestMissingConfig(t *testing.T) {
	v := newViper()
	v.Set("config", filepath.Join(t.TempDir(), "none.yaml"))
	if _, err := Load(v, false); err == nil {
		t.Error("explicit missing config must error")
	}
	v = newViper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load(v, false)
	if err != nil || len(cfg.Servers) != 0 {
		t.Errorf("optional default config: %v %v", cfg, err)
	}
}
