package postgres

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"testing"
	"time"
)

// newCert returns a self-signed certificate for name and its PEM form.
func newCert(t *testing.T, name string) (tls.Certificate, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key},
		string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// handshake accepts one connection the way a PostgreSQL server does and
// reports whether the client completed TLS and went on to send its startup message.
func handshake(t *testing.T, cert tls.Certificate) (address string, accepted <-chan bool) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan bool, 1)
	go func() {
		defer func() { _ = l.Close() }()
		c, err := l.Accept()
		if err != nil {
			done <- false
			return
		}
		defer func() { _ = c.Close() }()
		_ = c.SetDeadline(time.Now().Add(5 * time.Second))
		request := make([]byte, 8) // SSLRequest
		if _, err := io.ReadFull(c, request); err != nil {
			done <- false
			return
		}
		_, _ = c.Write([]byte("S"))
		s := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
		_, err = s.Read(make([]byte, 1))
		done <- err == nil
	}()
	return l.Addr().String(), done
}

func TestServerVerification(t *testing.T) {
	right, rightCA := newCert(t, "localhost")
	other, otherCA := newCert(t, "db.internal")
	for name, tc := range map[string]struct {
		cert tls.Certificate
		mode TLSMode
		ca   string
		want bool
	}{
		"required, right host and ca":  {right, TLSRequired, rightCA, true},
		"empty mode verifies":          {other, "", otherCA, false},
		"required, wrong host":         {other, TLSRequired, otherCA, false},
		"required, unknown ca":         {right, TLSRequired, "", false},
		"required, wrong ca":           {right, TLSRequired, otherCA, false},
		"verify-ca ignores the host":   {other, TLSVerifyCA, otherCA, true},
		"verify-ca, wrong ca":          {right, TLSVerifyCA, otherCA, false},
		"skip-verify accepts anything": {other, TLSSkipVerify, "", true},
	} {
		t.Run(name, func(t *testing.T) {
			address, accepted := handshake(t, tc.cert)
			_, port, _ := net.SplitHostPort(address)
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, err := NewDB(ctx, Config{
				Address: "localhost:" + port, Username: "u", Password: "p", Database: "d", TLSMode: tc.mode, TLSCA: tc.ca,
			})
			if err == nil {
				t.Fatal("connected to a server that never answered")
			}
			if got := <-accepted; got != tc.want {
				t.Fatalf("accepted=%v, want %v (%v)", got, tc.want, err)
			}
		})
	}
}
