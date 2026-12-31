// SPDX-License-Identifier: MIT

package fleet

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"time"

	"github.com/evcorehq/virtual-evse/profile"
)

// ErrInvalidCA is the error that every wrong station CA wraps.
var ErrInvalidCA = errors.New("invalid station CA")

const (
	// certificateLife is how long the certificate of a station is valid, at
	// most as long as its CA.
	certificateLife = 365 * 24 * time.Hour
	// clockSkew makes a certificate valid for a CSMS whose clock is behind.
	clockSkew = time.Hour
	wrapCA    = "%w: %w"
)

// StationCA is a certificate authority that issues the client certificates of
// a fleet, one for each station (OCPP 2.0.1 and 2.1 Part 2, A00.FR.427). Make
// one with [ParseStationCA].
type StationCA struct {
	certificate *x509.Certificate
	key         crypto.Signer
	algorithm   x509.SignatureAlgorithm
	// chain is what a station sends after its own certificate.
	chain string
}

// ParseStationCA reads a CA from its certificate and its private key, both as
// PEM. The key is RSA or ECDSA, without a passphrase. The subject of the
// certificate has an organizationName, because each station gets it. Its
// error wraps [ErrInvalidCA].
func ParseStationCA(certificate, key string) (*StationCA, error) {
	// Its error never has a part of the key.
	pair, err := tls.X509KeyPair([]byte(certificate), []byte(key))
	if err != nil {
		return nil, fmt.Errorf(wrapCA, ErrInvalidCA, err)
	}

	err = checkCA(pair.Leaf)
	if err != nil {
		return nil, err
	}

	authority := &StationCA{
		certificate: pair.Leaf, key: nil,
		algorithm: x509.UnknownSignatureAlgorithm, chain: "",
	}

	// OCPP 2.0.1 and 2.1 Part 2, A00.FR.505 and A00.FR.506.
	switch signer := pair.PrivateKey.(type) {
	case *ecdsa.PrivateKey:
		authority.key = signer
		authority.algorithm = x509.ECDSAWithSHA256
	case *rsa.PrivateKey:
		authority.key = signer
		authority.algorithm = x509.SHA256WithRSAPSS
	default:
		return nil, wrongCA("its key is not RSA or ECDSA")
	}

	// The CSMS has the root, and needs what is between it and the station.
	if pair.Leaf.CheckSignatureFrom(pair.Leaf) != nil {
		authority.chain = certificate
	}

	return authority, nil
}

func checkCA(certificate *x509.Certificate) error {
	subject := certificate.Subject

	switch {
	case !certificate.IsCA:
		return wrongCA("%q is not a certificate authority", subject)
	case certificate.KeyUsage != none &&
		certificate.KeyUsage&x509.KeyUsageCertSign == none:
		return wrongCA("%q may not sign certificates", subject)
	case len(subject.Organization) == none:
		return wrongCA("%q has no organizationName", subject)
	case time.Now().After(certificate.NotAfter):
		return wrongCA("%q has expired", subject)
	case time.Now().Before(certificate.NotBefore):
		return wrongCA("%q is not valid yet", subject)
	default:
		return nil
	}
}

// issue returns the profile with a new certificate, with its intermediates,
// and its private key. The subject has what a CSMS checks: the name of
// the owner and the serial number of the station (OCPP 2.0.1 and 2.1 Part 2,
// A00.FR.404 and A00.FR.405).
func (c *StationCA) issue(prof profile.Profile) (profile.Profile, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return prof, fmt.Errorf(wrapCA, ErrInvalidCA, err)
	}

	end := time.Now().Add(certificateLife)
	if end.After(c.certificate.NotAfter) {
		end = c.certificate.NotAfter
	}

	//nolint:exhaustruct_v5 // the rest has no meaning for a client
	template := &x509.Certificate{
		//nolint:exhaustruct_v5 // no other name
		Subject: pkix.Name{
			Organization: c.certificate.Subject.Organization,
			CommonName:   prof.SerialNumber(),
		},
		NotBefore:             time.Now().Add(-clockSkew),
		NotAfter:              end,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
		SignatureAlgorithm:    c.algorithm,
	}

	signed, err := x509.CreateCertificate(rand.Reader, template,
		c.certificate, key.Public(), c.key)
	if err != nil {
		return prof, fmt.Errorf(wrapCA, ErrInvalidCA, err)
	}

	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return prof, fmt.Errorf(wrapCA, ErrInvalidCA, err)
	}

	prof.Certificate = textOf("CERTIFICATE", signed) + c.chain
	prof.CertificateKey = textOf("PRIVATE KEY", private)

	return prof, nil
}

// WithCertificate returns the profile of a station with a certificate that
// StationCA issues for it, a new one with each call. Without StationCA it
// returns prof, and with an Enrolment prof with a new password. [Fleet.Run]
// does so before it starts a station.
func (p Plan) WithCertificate(prof profile.Profile) (profile.Profile, error) {
	if p.Enrolment != nil {
		prof.BasicAuthPassword = newPassword()

		return prof, nil
	}

	if p.StationCA == nil {
		return prof, nil
	}

	return p.StationCA.issue(prof)
}

func textOf(kind string, data []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{
		Type: kind, Headers: nil, Bytes: data,
	}))
}

func wrongCA(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalidCA, fmt.Sprintf(format, args...))
}
