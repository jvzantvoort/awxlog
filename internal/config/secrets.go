package config

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Credentials are the resolved secrets for one server. Never log them.
type Credentials struct {
	Token    string
	Username string
	Password string
}

// ExpandHome expands a leading ~ to the user's home directory.
func ExpandHome(p string) string {
	if p == "~" || strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`) {
		if h, err := os.UserHomeDir(); err == nil {
			return filepath.Join(h, p[1:])
		}
	}
	return p
}

// Credentials resolves the secret. Precedence for tokens follows
// data-model.md ServerConfig.token_env > token_file > token (R3).
func (s *ServerConfig) Credentials() (Credentials, error) {
	switch {
	case s.TokenEnv != "":
		t := strings.TrimSpace(os.Getenv(s.TokenEnv))
		if t == "" {
			return Credentials{}, &FieldError{Server: s.Name, Field: "token_env", Msg: fmt.Sprintf("environment variable %s is empty or unset", s.TokenEnv)}
		}
		return Credentials{Token: t}, nil
	case s.TokenFile != "":
		b, err := os.ReadFile(ExpandHome(s.TokenFile))
		if err != nil {
			return Credentials{}, &FieldError{Server: s.Name, Field: "token_file", Msg: "cannot read token file: " + pathErr(err)}
		}
		t := strings.TrimSpace(string(b))
		if t == "" {
			return Credentials{}, &FieldError{Server: s.Name, Field: "token_file", Msg: "token file is empty"}
		}
		return Credentials{Token: t}, nil
	case s.Token != "":
		return Credentials{Token: s.Token}, nil
	}
	pw := s.Password
	if s.PasswordEnv != "" {
		pw = os.Getenv(s.PasswordEnv)
		if pw == "" {
			return Credentials{}, &FieldError{Server: s.Name, Field: "password_env", Msg: fmt.Sprintf("environment variable %s is empty or unset", s.PasswordEnv)}
		}
	}
	return Credentials{Username: s.Username, Password: pw}, nil
}

// pathErr strips the content-free *PathError prefix but keeps the reason.
func pathErr(err error) string {
	if pe, ok := err.(*os.PathError); ok {
		return pe.Path + ": " + pe.Err.Error()
	}
	return err.Error()
}

// literalSecretWarnings warns when the config file holds literal secrets and
// is readable by group/others (FR-008).
func literalSecretWarnings(file string, servers map[string]*ServerConfig) []string {
	// Unix permission bits are not meaningful on Windows (always 0666/0444).
	if file == "" || runtime.GOOS == "windows" {
		return nil
	}
	hasLiteral := false
	for _, s := range servers {
		if s.Token != "" || s.Password != "" {
			hasLiteral = true
			break
		}
	}
	if !hasLiteral {
		return nil
	}
	fi, err := os.Stat(file)
	if err != nil {
		return nil
	}
	if fi.Mode().Perm()&0o077 != 0 {
		return []string{fmt.Sprintf("config file %s contains literal secrets and is readable by group/others (mode %04o); run chmod 600 or use token_env/token_file", file, fi.Mode().Perm())}
	}
	return nil
}
