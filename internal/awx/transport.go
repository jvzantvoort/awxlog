// Package awx is a read-only client for the AWX / AAP controller / Ascender REST API.
package awx

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"

	"github.com/jvzantvoort/awxlog/internal/config"
)

// TLS modes reported by `awxlog ping`.
const (
	TLSVerified   = "verified"
	TLSCustomCA   = "custom-ca"
	TLSUnverified = "UNVERIFIED"
	TLSNone       = "none" // plain http
)

// newTransport builds the per-server transport (R4). insecure forces
// InsecureSkipVerify (data-model.md ServerConfig.insecure_skip_verify or --insecure).
func newTransport(s *config.ServerConfig, insecure bool) (*http.Transport, string, error) {
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	mode := TLSVerified
	if s.CAFile != "" {
		pool, err := x509.SystemCertPool()
		if err != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		pem, err := os.ReadFile(config.ExpandHome(s.CAFile))
		if err != nil {
			return nil, "", &config.FieldError{Server: s.Name, Field: "ca_file", Msg: "cannot read: " + err.Error()}
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, "", &config.FieldError{Server: s.Name, Field: "ca_file", Msg: "no PEM certificates found"}
		}
		tlsCfg.RootCAs = pool
		mode = TLSCustomCA
	}
	if insecure || s.InsecureSkipVerify {
		tlsCfg.InsecureSkipVerify = true //nolint:gosec // explicit per-server opt-in, warned about (FR-005)
		mode = TLSUnverified
	}
	proxy := http.ProxyFromEnvironment
	if s.Proxy != "" {
		pu, err := url.Parse(s.Proxy)
		if err != nil {
			return nil, "", &config.FieldError{Server: s.Name, Field: "proxy", Msg: err.Error()}
		}
		proxy = http.ProxyURL(pu)
	}
	if u, err := url.Parse(s.URL); err == nil && u.Scheme == "http" {
		mode = TLSNone
	}
	tr := &http.Transport{
		Proxy:                 proxy,
		DialContext:           (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSClientConfig:       tlsCfg,
		TLSHandshakeTimeout:   30 * time.Second,
		ResponseHeaderTimeout: s.Timeout,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   8,
		ForceAttemptHTTP2:     true,
	}
	return tr, mode, nil
}

// authTransport adds credentials, but only for requests to the configured host,
// so redirects to other hosts never receive the token (FR-007).
type authTransport struct {
	base  http.RoundTripper
	host  string
	creds config.Credentials
	ua    string
}

func (a *authTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("User-Agent", a.ua)
	if r.Header.Get("Accept") == "" {
		r.Header.Set("Accept", "application/json")
	}
	if r.URL.Host == a.host {
		switch {
		case a.creds.Token != "":
			r.Header.Set("Authorization", "Bearer "+a.creds.Token)
		case a.creds.Username != "":
			r.SetBasicAuth(a.creds.Username, a.creds.Password)
		}
	}
	return a.base.RoundTrip(r)
}

func userAgent(v string) string { return fmt.Sprintf("awxlog/%s", v) }
