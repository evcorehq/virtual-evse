// SPDX-License-Identifier: MIT

package profile

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"strings"
	"unicode"
	"unicode/utf8"
)

// pemCertificate is the type of a certificate in a PEM text.
const pemCertificate = "CERTIFICATE"

const (
	// maxOrganizationLength is ub-organization-name of RFC 5280, appendix A.1.
	maxOrganizationLength = 64
	// countryLength is ub-country-name-alpha-length of RFC 5280.
	countryLength = 2
	capitals      = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
)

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

// checkCertificateNames checks the names for a certificate request.
func (p Profile) checkCertificateNames() error {
	if p.OrganizationName == "" && p.CountryName == "" {
		return nil
	}

	err := p.checkOrganization()
	if err != nil {
		return err
	}

	if len(p.CountryName) != countryLength ||
		strings.Trim(p.CountryName, capitals) != "" {
		return invalid(fieldCountry, "%q is not two capital letters",
			p.CountryName)
	}

	return nil
}

func (p Profile) checkOrganization() error {
	name := p.OrganizationName

	switch {
	case strings.TrimSpace(name) == "":
		return invalid(fieldOrganization, reasonEmpty)
	case utf8.RuneCountInString(name) > maxOrganizationLength:
		return invalid(fieldOrganization, "longer than %d characters",
			maxOrganizationLength)
	case p.OCPPVersion == OCPP16 && strings.ContainsFunc(name, isNotASCII):
		return invalid(fieldOrganization,
			"%q has a character that OCPP 1.6 forbids", name)
	case !utf8.ValidString(name),
		strings.ContainsFunc(name, unicode.IsControl):
		return invalid(fieldOrganization, "%q has a control character", name)
	default:
		return nil
	}
}
