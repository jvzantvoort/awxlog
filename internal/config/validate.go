package config

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// nameRe is the constraint on data-model.md ServerConfig.name.
var nameRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// FieldError names the server and field that failed validation.
type FieldError struct {
	Server string
	Field  string
	Msg    string
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("server %q: %s: %s", e.Server, e.Field, e.Msg)
}

// Validate checks every server definition; the returned error joins all problems.
// Non-fatal findings (plain http) are appended to c.Warnings.
func (c *Config) Validate() error {
	var errs []error
	for _, n := range c.Names() {
		s := c.Servers[n]
		ws, err := s.Validate()
		c.Warnings = append(c.Warnings, ws...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	if c.Concurrency < 1 {
		errs = append(errs, fmt.Errorf("concurrency must be >= 1, got %d", c.Concurrency))
	}
	return errors.Join(errs...)
}

// Validate checks one server (data-model.md ServerConfig rules).
func (s *ServerConfig) Validate() (warnings []string, err error) {
	var errs []error
	fe := func(field, msg string) { errs = append(errs, &FieldError{Server: s.Name, Field: field, Msg: msg}) }

	if !nameRe.MatchString(s.Name) {
		fe("name", "must match ^[A-Za-z0-9._-]+$")
	}
	if s.URL == "" {
		fe("url", "is required")
	} else if u, perr := url.Parse(s.URL); perr != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		fe("url", "must be an absolute http(s) URL")
	} else if u.Scheme == "http" {
		warnings = append(warnings, fmt.Sprintf("server %q uses plain http: traffic and credentials are not encrypted", s.Name))
	}
	switch s.Type {
	case TypeAuto, TypeAWX, TypeAAP, TypeAscender:
	default:
		fe("type", "must be one of auto, awx, aap, ascender")
	}
	if s.APIPath != "" && !strings.HasPrefix(s.APIPath, "/") {
		fe("api_path", "must start with /")
	}
	if s.Retries != nil && *s.Retries < 0 {
		fe("retries", "must be >= 0")
	}
	if s.Proxy != "" {
		if u, perr := url.Parse(s.Proxy); perr != nil || u.Host == "" {
			fe("proxy", "must be an absolute URL")
		}
	}

	tokenSources := 0
	for _, v := range []string{s.Token, s.TokenEnv, s.TokenFile} {
		if v != "" {
			tokenSources++
		}
	}
	hasBasic := s.Username != "" || s.Password != "" || s.PasswordEnv != ""
	switch {
	case tokenSources > 0 && hasBasic:
		fe("auth", "configure either a token (token/token_env/token_file) or username/password, not both")
	case tokenSources == 0 && !hasBasic:
		fe("auth", "no credentials: set token_env, token_file, token or username with password/password_env")
	case hasBasic && s.Username == "":
		fe("username", "is required with password/password_env")
	case hasBasic && s.Password == "" && s.PasswordEnv == "":
		fe("password", "set password_env or password")
	}
	return warnings, errors.Join(errs...)
}
