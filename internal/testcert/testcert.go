// SPDX-License-Identifier: MIT

// Package testcert makes certificates for the tests of this module.
package testcert

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"testing"
	"time"
)

// Owner is the organizationName of every certificate.
const Owner = "EVCore"

// CA is a certificate authority with its key.
type CA struct {
	// Certificate and Key are PEM.
	Certificate, Key string

	parsed *x509.Certificate
	signer crypto.Signer
}

// New returns a self-signed authority with an ECDSA key. change changes it
// before it is signed.
func New(t *testing.T, change func(*x509.Certificate)) *CA {
	t.Helper()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return WithKey(t, key, nil, change)
}

// WithKey returns an authority with this key, signed by parent. Without a
// parent it signs itself.
func WithKey(
	t *testing.T, key crypto.Signer, parent *CA,
	change func(*x509.Certificate),
) *CA {
	t.Helper()

	//nolint:exhaustruct_v5 // the rest has no meaning for a test
	template := &x509.Certificate{
		//nolint:exhaustruct_v5 // no other name
		Subject: pkix.Name{
			Organization: []string{Owner}, CommonName: t.Name(),
		},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	change(template)

	above, signer := template, key
	if parent != nil {
		above, signer = parent.parsed, parent.signer
	}

	signed, err := x509.CreateCertificate(rand.Reader, template, above,
		key.Public(), signer)
	if err != nil {
		t.Fatal(err)
	}

	parsed, err := x509.ParseCertificate(signed)
	if err != nil {
		t.Fatal(err)
	}

	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	return &CA{
		Certificate: text("CERTIFICATE", signed),
		Key:         text("PRIVATE KEY", private),
		parsed:      parsed, signer: key,
	}
}

// Plain changes nothing.
func Plain(*x509.Certificate) {}

func text(kind string, data []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{
		Type: kind, Headers: nil, Bytes: data,
	}))
}
