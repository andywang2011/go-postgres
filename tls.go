package postgres

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"
)

// effectiveTLSMode maps the empty value to the secure default.
func (c Config) effectiveTLSMode() TLSMode {
	if c.TLSMode == "" {
		return TLSRequired
	}
	return c.TLSMode
}

// validateStructuredTLS checks TLSMode and TLSCA for the structured (non-DSN) form.
func (c Config) validateStructuredTLS() error {
	host, _, err := splitAddress(c.Address)
	if err != nil {
		return fmt.Errorf("%w: address: %w", ErrInvalidConfig, err)
	}
	mode := c.effectiveTLSMode()
	// Giving up server verification or encryption toward another machine is an
	// explicit opt-in.
	if (mode == TLSSkipVerify || mode == TLSDisabled) && !c.AllowUnsafeDSN && !localHost(host) {
		return fmt.Errorf("%w: tls_mode %q toward a non-local host needs AllowUnsafeDSN", ErrInvalidConfig, mode)
	}
	if _, err := c.tlsConfig(host); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidConfig, err)
	}
	return nil
}

// tlsConfig returns the TLS settings toward host, nil for TLSDisabled.
func (c Config) tlsConfig(host string) (*tls.Config, error) {
	mode := c.effectiveTLSMode()
	switch mode {
	case TLSDisabled:
		return nil, nil
	case TLSSkipVerify:
		return &tls.Config{
			MinVersion:         tls.VersionTLS12,
			ServerName:         host,
			InsecureSkipVerify: true, //nolint:gosec // G402: chosen explicitly by the caller (TLSSkipVerify)
		}, nil
	case TLSRequired, TLSVerifyCA:
	default:
		return nil, fmt.Errorf("unknown tls_mode %q (use required, verify-ca, skip-verify or disabled)", c.TLSMode)
	}
	var pool *x509.CertPool // nil: the roots of the system
	if c.TLSCA != "" {
		pool = x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(c.TLSCA)) {
			return nil, errors.New("tls_ca is not valid PEM")
		}
	}
	if mode == TLSVerifyCA {
		if pool == nil {
			return nil, fmt.Errorf("tls_mode %q requires tls_ca", mode)
		}
		return verifyCAConfig(pool, host), nil
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool, ServerName: host}, nil
}

// verifyCAConfig verifies the certificate chain against pool but not the host name (verify-ca).
//
// The chain is checked in VerifyConnection rather than VerifyPeerCertificate:
// VerifyConnection runs on every handshake, including resumed sessions, so a
// resumed session cannot bypass the check.
func verifyCAConfig(pool *x509.CertPool, host string) *tls.Config {
	return &tls.Config{
		MinVersion:         tls.VersionTLS12,
		RootCAs:            pool,
		ServerName:         host,
		InsecureSkipVerify: true, //nolint:gosec // G402: Go's built-in verification is replaced by VerifyConnection below; host name is intentionally not checked (verify-ca)
		VerifyConnection: func(cs tls.ConnectionState) error {
			certs := cs.PeerCertificates
			if len(certs) == 0 {
				return errors.New("postgres: server presented no certificate")
			}
			inter := x509.NewCertPool()
			for _, cert := range certs[1:] {
				inter.AddCert(cert)
			}
			_, err := certs[0].Verify(x509.VerifyOptions{Roots: pool, Intermediates: inter})
			return err
		},
	}
}

// validateRawDSN rejects a ready-made DSN that would send data to another
// machine without a verified, encrypted connection, unless AllowUnsafeDSN is set.
func (c Config) validateRawDSN() error {
	parsed, err := parseDSN(c.DSN)
	if err != nil {
		return err
	}
	if c.AllowUnsafeDSN {
		return nil
	}
	// The driver lists every host, and every way it would try to reach it
	// (sslmode=prefer: with TLS, then without), as a fallback of the first.
	type target struct {
		host string
		tls  *tls.Config
	}
	targets := []target{{parsed.Host, parsed.TLSConfig}}
	for _, f := range parsed.Fallbacks {
		targets = append(targets, target{f.Host, f.TLSConfig})
	}
	for _, t := range targets {
		if localHost(t.host) {
			continue
		}
		if t.tls == nil {
			return fmt.Errorf("%w: dsn permits a connection without TLS to %s; use sslmode=verify-full, or AllowUnsafeDSN on a trusted network", ErrInvalidConfig, t.host)
		}
		if t.tls.InsecureSkipVerify && t.tls.VerifyPeerCertificate == nil && t.tls.VerifyConnection == nil {
			return fmt.Errorf("%w: dsn does not verify the server %s (sslmode=require only encrypts); use sslmode=verify-full, or AllowUnsafeDSN on a trusted network", ErrInvalidConfig, t.host)
		}
	}
	return nil
}

// parseDSN parses a ready-made DSN. The error does not carry the cause: the
// driver's message can quote parts of the DSN, and with them the password.
func parseDSN(dsn string) (*pgx.ConnConfig, error) {
	parsed, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("%w: dsn cannot be parsed (percent-encode special characters in a URL)", ErrInvalidConfig)
	}
	return parsed, nil
}

// localHost reports whether host is this machine: loopback or a unix socket directory.
func localHost(host string) bool {
	if host == "localhost" || strings.HasPrefix(host, "/") || strings.HasPrefix(host, "@") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
