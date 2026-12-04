package awx_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/awx/fake"
	"github.com/jvzantvoort/awxlog/internal/config"
)

func server(t *testing.T, opt fake.Options) *fake.Server {
	t.Helper()
	if opt.Token == "" {
		opt.Token = "tok"
	}
	s := fake.New(opt)
	t.Cleanup(s.Close)
	return s
}

func cfgFor(s *fake.Server) *config.ServerConfig {
	r := 3
	return &config.ServerConfig{Name: "lab", URL: s.URL, Token: "tok", Timeout: 5 * time.Second, Retries: &r, RetryWait: time.Millisecond}
}

func noSleep(context.Context, time.Duration) error { return nil }

// US4-1/2: refused by default, accepted with ca_file, accepted with a warning when skipping verification.
func TestTLSModes(t *testing.T) {
	s := server(t, fake.Options{})
	ctx := context.Background()

	c, err := awx.New(cfgFor(s), awx.Options{})
	if err != nil {
		t.Fatal(err)
	}
	err = c.Detect(ctx)
	if !awx.IsTLS(err) || !strings.Contains(err.Error(), "ca_file") || !strings.Contains(err.Error(), "insecure_skip_verify") {
		t.Fatalf("want TLS error with hint, got %v", err)
	}

	cfg := cfgFor(s)
	cfg.CAFile = s.WriteCA(t.TempDir())
	c, _ = awx.New(cfg, awx.Options{})
	if err := c.Detect(ctx); err != nil || c.TLSMode != awx.TLSCustomCA {
		t.Fatalf("ca_file: %v mode=%s", err, c.TLSMode)
	}

	var logs bytes.Buffer
	cfg = cfgFor(s)
	cfg.InsecureSkipVerify = true
	c, _ = awx.New(cfg, awx.Options{Logger: slog.New(slog.NewTextHandler(&logs, nil))})
	if err := c.Detect(ctx); err != nil || c.TLSMode != awx.TLSUnverified {
		t.Fatalf("skip verify: %v", err)
	}
	if !strings.Contains(logs.String(), "TLS verification disabled") || !strings.Contains(logs.String(), "server=lab") {
		t.Errorf("missing warning: %s", logs.String())
	}

	c, _ = awx.New(cfgFor(s), awx.Options{Insecure: true})
	if err := c.Detect(ctx); err != nil {
		t.Errorf("--insecure: %v", err)
	}
}

func TestBadCAFile(t *testing.T) {
	s := server(t, fake.Options{})
	cfg := cfgFor(s)
	cfg.CAFile = "/nonexistent/ca.pem"
	if _, err := awx.New(cfg, awx.Options{}); err == nil || !strings.Contains(err.Error(), "ca_file") {
		t.Errorf("want ca_file error, got %v", err)
	}
}

// R2: AAP 2.5 gateway prefix is detected; type is reported.
func TestDetectControllerPrefix(t *testing.T) {
	s := server(t, fake.Options{Prefix: "/api/controller/v2/", Type: "aap"})
	cfg := cfgFor(s)
	cfg.InsecureSkipVerify = true
	c, _ := awx.New(cfg, awx.Options{})
	if err := c.Detect(context.Background()); err != nil {
		t.Fatal(err)
	}
	if c.APIPath() != "/api/controller/v2/" || c.ServerType != "aap" || c.ServerVersion == "" {
		t.Errorf("detected %s %s %s", c.APIPath(), c.ServerType, c.ServerVersion)
	}
}

func TestAuthFailure(t *testing.T) {
	s := server(t, fake.Options{Type: "ascender"})
	cfg := cfgFor(s)
	cfg.InsecureSkipVerify = true
	cfg.Token = "wrong"
	c, _ := awx.New(cfg, awx.Options{})
	_, err := c.GetJSON(context.Background(), "config/", nil, nil)
	if !awx.IsAuth(err) || strings.Contains(err.Error(), "wrong") {
		t.Errorf("want auth error without secret, got %v", err)
	}
}
