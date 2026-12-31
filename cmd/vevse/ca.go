// SPDX-License-Identifier: MIT

package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const (
	// The files of the CA, as the guides name them.
	fileStationCA    = "station-ca.crt"
	fileStationCAKey = "station-ca.key"

	flagOrganization = "organization"

	certificateMode = 0o644
	keyMode         = 0o600
	day             = 24 * time.Hour
	defaultDays     = 365
	leastDays       = 1
	mostDays        = 36500 // 100 years
	// clockSkew makes the CA valid for a CSMS whose clock is behind.
	clockSkew = time.Hour
	wrapCA    = "%w: make the CA: %w"
)

func newCACmd(opts *options) *cobra.Command {
	cmd := newGroup("ca", "Make a certificate authority for tests", "")
	cmd.AddCommand(newCACreate(opts))

	return cmd
}

// caFlags describe a new CA.
type caFlags struct {
	folder, organization string
	days                 int
}

func (c *caFlags) flags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&c.organization, flagOrganization, "",
		"organizationName of the CA and of the certificates that it issues: "+
			"the operator that your CSMS expects")
	cmd.Flags().StringVar(&c.folder, "dir", ".", "folder of the two files")
	cmd.Flags().IntVar(&c.days, "days", defaultDays,
		"days until the CA expires")
	_ = cmd.MarkFlagRequired(flagOrganization) // the flag exists
}

// create writes the CA and returns its files.
func (c *caFlags) create() (caFiles, error) {
	var none caFiles

	if c.organization == "" || c.days < leastDays || c.days > mostDays {
		return none, fmt.Errorf("%w: --%s must have a name, and --days be "+
			"%d to %d", errUsage, flagOrganization, leastDays, mostDays)
	}

	made, err := makeCA(c.organization, time.Duration(c.days)*day)
	if err != nil {
		return none, fmt.Errorf(wrapCA, errFailed, err)
	}

	return writeCA(c.folder, made)
}

func newCACreate(opts *options) *cobra.Command {
	var authority caFlags

	cmd := &cobra.Command{
		Use:   "create",
		Short: "Write a new CA for --station-ca, and its key",
		Long: "create writes " + fileStationCA + " and " + fileStationCAKey +
			" for --station-ca and --station-ca-key, and never replaces a " +
			"file. Your CSMS must trust " + fileStationCA + " for the client " +
			"certificates of its stations. Keep the key to yourself. The CA " +
			"is for tests.",
		Args: cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			files, err := authority.create()
			if err != nil {
				return err
			}

			return opts.print(strings.Join(files.lines(), "\n"), files)
		},
	}
	authority.flags(cmd)

	return cmd
}

// authority is a CA and its key, both as PEM.
type authority struct{ certificate, key []byte }

func makeCA(organization string, life time.Duration) (authority, error) {
	none := authority{certificate: nil, key: nil}

	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return none, err //nolint:wrapcheck // the caller does
	}

	now := time.Now()
	//nolint:exhaustruct_v5 // the rest has no meaning for a CA
	template := &x509.Certificate{
		//nolint:exhaustruct_v5 // no other name
		Subject: pkix.Name{
			Organization: []string{organization},
			CommonName:   "virtual-evse test CA",
		},
		NotBefore:             now.Add(-clockSkew),
		NotAfter:              now.Add(life),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	signed, err := x509.CreateCertificate(rand.Reader, template, template,
		signer.Public(), signer)
	if err != nil {
		return none, err //nolint:wrapcheck // the caller does
	}

	private, err := x509.MarshalPKCS8PrivateKey(signer)
	if err != nil {
		return none, err //nolint:wrapcheck // the caller does
	}

	return authority{
		certificate: pem.EncodeToMemory(&pem.Block{
			Type: "CERTIFICATE", Headers: nil, Bytes: signed,
		}),
		key: pem.EncodeToMemory(&pem.Block{
			Type: "PRIVATE KEY", Headers: nil, Bytes: private,
		}),
	}, nil
}

// caFiles are the paths of a CA and its key.
type caFiles struct {
	Certificate string `json:"certificate"`
	Key         string `json:"key"`
}

// lines says what each file is for.
func (c caFiles) lines() []string {
	return []string{
		c.Certificate + ": your CSMS must trust it", c.Key + ": its key",
	}
}

// writeCA writes both files, or none.
func writeCA(folder string, made authority) (caFiles, error) {
	files := caFiles{
		Certificate: filepath.Join(folder, fileStationCA),
		Key:         filepath.Join(folder, fileStationCAKey),
	}

	err := writeNew(files.Key, made.key, keyMode)
	if err != nil {
		return files, err
	}

	err = writeNew(files.Certificate, made.certificate, certificateMode)
	if err != nil {
		return files, errors.Join(err, os.Remove(files.Key))
	}

	return files, nil
}

// writeNew writes a file that does not exist yet.
func writeNew(path string, data []byte, mode os.FileMode) error {
	//nolint:gosec // the user's own file
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("%w: %w", errFailed, err)
	}

	return fill(file, data)
}

// fill writes the data to a new file and closes it. After an error it leaves
// no file, so that the user can try again.
func fill(file *os.File, data []byte) error {
	_, err := file.Write(data)

	err = errors.Join(err, file.Close())
	if err != nil {
		return fmt.Errorf("%w: %w", errFailed,
			errors.Join(err, os.Remove(file.Name())))
	}

	return nil
}
