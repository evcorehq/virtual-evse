// SPDX-License-Identifier: MIT

package profile

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
)

// pemCertificate is the type of a certificate in a PEM text.
const pemCertificate = "CERTIFICATE"

// checkRootCA checks that every root certificate is one of an authority. The
// station would refuse the CSMS without a reason that a user can see.
func (p Profile) checkRootCA() error {
	rest := []byte(p.CSMSRootCA)

	for string(rest) != "" {
		var block *pem.Block

		block, rest = pem.Decode(rest)
		if block == nil || block.Type != pemCertificate {
			return invalid(fieldRootCA, "it is not PEM with only certificates")
		}

		err := checkAuthority(block.Bytes)
		if err != nil {
			return err
		}

		rest = bytes.TrimSpace(rest)
	}

	return nil
}

func checkAuthority(data []byte) error {
	root, err := x509.ParseCertificate(data)
	if err != nil {
		return invalid(fieldRootCA, "%v", err)
	}

	if !root.IsCA {
		return invalid(fieldRootCA, "%q is not a certificate authority",
			root.Subject)
	}

	return nil
}

// checkCertificate checks that the client certificate and its key are there,
// and that they belong together.
func (p Profile) checkCertificate() error {
	if p.Certificate == "" && p.CertificateKey == "" {
		if p.SecurityProfile == SecurityProfileMTLS {
			return invalid(fieldCertificate,
				"security profile 3 needs a certificate and its key")
		}

		return nil
	}

	// Its error never has a part of the key.
	_, err := tls.X509KeyPair([]byte(p.Certificate), []byte(p.CertificateKey))
	if err != nil {
		return invalid(fieldCertificate, "%v", err)
	}

	return nil
}
