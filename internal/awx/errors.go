package awx

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/http"
)

// APIError is a non-2xx response.
type APIError struct {
	Server string
	Status int
	Path   string
	Body   string
}

func (e *APIError) Error() string {
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Sprintf("server %q: authentication failed (HTTP %d) for %s", e.Server, e.Status, e.Path)
	case http.StatusNotFound:
		return fmt.Sprintf("server %q: not found: %s", e.Server, e.Path)
	}
	msg := fmt.Sprintf("server %q: HTTP %d for %s", e.Server, e.Status, e.Path)
	if e.Body != "" {
		msg += ": " + e.Body
	}
	return msg
}

// IsNotFound reports a 404.
func IsNotFound(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.Status == http.StatusNotFound
}

// IsAuth reports a 401/403.
func IsAuth(err error) bool {
	var ae *APIError
	return errors.As(err, &ae) && (ae.Status == http.StatusUnauthorized || ae.Status == http.StatusForbidden)
}

// TLSError is a certificate verification failure with a remediation hint (US4-1).
type TLSError struct {
	Server string
	Err    error
}

func (e *TLSError) Error() string {
	return fmt.Sprintf("server %q: certificate not trusted (%v); hint: set ca_file or insecure_skip_verify for this server", e.Server, e.Err)
}

func (e *TLSError) Unwrap() error { return e.Err }

// IsTLS reports a certificate error.
func IsTLS(err error) bool {
	var te *TLSError
	return errors.As(err, &te)
}

// asTLSError converts x509/tls verification failures into *TLSError.
func asTLSError(server string, err error) error {
	var (
		ua  x509.UnknownAuthorityError
		ci  x509.CertificateInvalidError
		he  x509.HostnameError
		cve *tls.CertificateVerificationError
	)
	if errors.As(err, &ua) || errors.As(err, &ci) || errors.As(err, &he) || errors.As(err, &cve) {
		return &TLSError{Server: server, Err: err}
	}
	return err
}
