package awx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/jvzantvoort/awxlog/internal/config"
	"github.com/jvzantvoort/awxlog/internal/version"
)

// Options tweak client construction.
type Options struct {
	// Insecure forces skip-verify for this server (--insecure).
	Insecure bool
	Logger   *slog.Logger
	// Sleep overrides the retry sleeper (tests).
	Sleep Sleeper
}

// Client talks to one server. It only ever issues GET requests.
type Client struct {
	Name      string
	TLSMode   string
	base      *url.URL
	http      *http.Client
	retries   int
	retryWait time.Duration
	timeout   time.Duration
	sleep     Sleeper
	log       *slog.Logger
	cfg       *config.ServerConfig

	mu            sync.Mutex
	apiPath       string
	detected      bool
	ServerType    string
	ServerVersion string
}

// New builds a client for s. Credentials are resolved here (never logged).
func New(s *config.ServerConfig, opt Options) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(s.URL, "/"))
	if err != nil {
		return nil, &config.FieldError{Server: s.Name, Field: "url", Msg: err.Error()}
	}
	creds, err := s.Credentials()
	if err != nil {
		return nil, err
	}
	tr, mode, err := newTransport(s, opt.Insecure)
	if err != nil {
		return nil, err
	}
	log := opt.Logger
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	sleep := opt.Sleep
	if sleep == nil {
		sleep = realSleep
	}
	c := &Client{
		Name:      s.Name,
		TLSMode:   mode,
		base:      u,
		retries:   s.RetryCount(),
		retryWait: s.RetryWait,
		timeout:   s.Timeout,
		sleep:     sleep,
		log:       log,
		cfg:       s,
		http: &http.Client{Transport: &authTransport{
			base: tr, host: u.Host, creds: creds, ua: userAgent(version.Version),
		}},
	}
	if s.APIPath != "" {
		c.apiPath = ensureSlash(s.APIPath)
	}
	switch mode {
	case TLSUnverified:
		log.Warn("TLS verification disabled", "server", s.Name)
	case TLSNone:
		log.Warn("plain http: traffic is not encrypted", "server", s.Name)
	}
	return c, nil
}

func ensureSlash(p string) string {
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p
}

// APIPath returns the detected (or configured) API base path.
func (c *Client) APIPath() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.apiPath
}

// URL returns the configured server URL.
func (c *Client) URL() string { return c.base.String() }

// resolve turns an API-relative path ("jobs/1/"), a server-absolute path
// ("/api/v2/jobs/?page=2") or a full URL (pagination "next") into a URL.
func (c *Client) resolve(p string, q url.Values) (*url.URL, error) {
	var u *url.URL
	switch {
	case strings.HasPrefix(p, "http://") || strings.HasPrefix(p, "https://"):
		pu, err := url.Parse(p)
		if err != nil {
			return nil, err
		}
		// Never follow a "next" link to another host with our credentials.
		ref := *c.base
		ref.Path, ref.RawQuery = pu.Path, pu.RawQuery
		u = &ref
	case strings.HasPrefix(p, "/"):
		pu, err := url.Parse(p)
		if err != nil {
			return nil, err
		}
		ref := *c.base
		ref.Path = strings.TrimRight(c.base.Path, "/") + pu.Path
		ref.RawQuery = pu.RawQuery
		u = &ref
	default:
		ref := *c.base
		ref.Path = strings.TrimRight(c.base.Path, "/") + c.APIPath() + p
		u = &ref
	}
	if len(q) > 0 {
		merged := u.Query()
		for k, vs := range q {
			merged[k] = vs
		}
		u.RawQuery = merged.Encode()
	}
	return u, nil
}

// send performs one GET and converts transport/HTTP errors.
// accept "" means application/json.
func (c *Client) send(ctx context.Context, u *url.URL, accept string) (*http.Response, time.Duration, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, 0, err
	}
	if accept != "" {
		req.Header.Set("Accept", accept)
	}
	start := time.Now()
	resp, err := c.http.Do(req)
	if err != nil {
		c.log.Debug("GET failed", "server", c.Name, "url", u.String(), "error", err.Error())
		return nil, 0, asTLSError(c.Name, err)
	}
	c.log.Debug("GET", "server", c.Name, "url", u.String(), "status", resp.StatusCode, "duration", time.Since(start).Round(time.Millisecond).String())
	if resp.StatusCode/100 != 2 {
		wait, _ := retryAfter(resp.Header)
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		_ = resp.Body.Close()
		return nil, wait, &APIError{Server: c.Name, Status: resp.StatusCode, Path: u.Path, Body: strings.TrimSpace(string(body))}
	}
	return resp, 0, nil
}

// GetJSON fetches path and decodes JSON into out; the raw body is returned too.
// Reading the body is inside the retry loop, so a dropped connection mid-body
// is retried (FR-006).
func (c *Client) GetJSON(ctx context.Context, p string, q url.Values, out any) (json.RawMessage, error) {
	if err := c.Detect(ctx); err != nil {
		return nil, err
	}
	return c.getJSONRaw(ctx, p, q, out)
}

func (c *Client) getJSONRaw(ctx context.Context, p string, q url.Values, out any) (json.RawMessage, error) {
	u, err := c.resolve(p, q)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = c.withRetry(ctx, u.Path, func() (time.Duration, error) {
		rctx, cancel := context.WithTimeout(ctx, c.timeout)
		defer cancel()
		resp, wait, err := c.send(rctx, u, "")
		if err != nil {
			return wait, err
		}
		defer func() { _ = resp.Body.Close() }()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return 0, fmt.Errorf("server %q: reading %s: %w", c.Name, u.Path, err)
		}
		raw = b
		return 0, nil
	})
	if err != nil {
		return nil, err
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			return nil, fmt.Errorf("server %q: decoding %s: %w", c.Name, u.Path, err)
		}
	}
	return raw, nil
}

// GetStream opens a streamed GET. Connection setup is retried; the body has
// no overall deadline but fails after `timeout` without any bytes (idle timeout).
func (c *Client) GetStream(ctx context.Context, p string, q url.Values) (io.ReadCloser, error) {
	if err := c.Detect(ctx); err != nil {
		return nil, err
	}
	u, err := c.resolve(p, q)
	if err != nil {
		return nil, err
	}
	var body io.ReadCloser
	err = c.withRetry(ctx, u.Path, func() (time.Duration, error) {
		sctx, cancel := context.WithCancel(ctx)
		// Streams are raw downloads (e.g. stdout txt_download): AWX answers
		// 406 Not Acceptable when only application/json is accepted.
		resp, wait, err := c.send(sctx, u, "*/*")
		if err != nil {
			cancel()
			return wait, err
		}
		body = newIdleReader(resp.Body, c.timeout, cancel)
		return 0, nil
	})
	return body, err
}

// idleReader cancels the request when no bytes arrive for `idle`.
type idleReader struct {
	rc     io.ReadCloser
	timer  *time.Timer
	idle   time.Duration
	cancel context.CancelFunc
}

func newIdleReader(rc io.ReadCloser, idle time.Duration, cancel context.CancelFunc) *idleReader {
	return &idleReader{rc: rc, idle: idle, cancel: cancel, timer: time.AfterFunc(idle, cancel)}
}

func (r *idleReader) Read(p []byte) (int, error) {
	n, err := r.rc.Read(p)
	if n > 0 {
		r.timer.Reset(r.idle)
	}
	return n, err
}

func (r *idleReader) Close() error {
	r.timer.Stop()
	err := r.rc.Close()
	r.cancel()
	return err
}
