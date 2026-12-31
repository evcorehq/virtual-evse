// SPDX-License-Identifier: MIT

package station

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/evcorehq/virtual-evse/render"
)

const (
	// profileCertificates has the certificates of the profile of the last
	// start, as the profile had them: the root, separator and the client
	// certificate.
	profileCertificates = render.CertificatesDir + "/profile.pem"
	separator           = "client certificate:\n"
	// The names of the client certificate of the profile and its key.
	certificateFile = render.CertificateDir + "/profile.pem"
	keyFile         = render.CertificateDir + "/profile.key"
)

// writeCertificates puts the certificates of the profile where EVerest reads
// them. EVerest writes there those that the CSMS installs. So a profile with
// other certificates than at the last start replaces them all, and an
// unchanged one keeps them.
func (s *Station) writeCertificates() error {
	old, err := os.ReadFile(s.file(profileCertificates))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf(wrapStation, err)
	}

	want := s.cfg.Profile.CSMSRootCA + separator + s.cfg.Profile.Certificate
	if err == nil && string(old) == want {
		return nil
	}

	err = errors.Join(
		os.RemoveAll(s.file(render.CertificatesDir)),
		os.MkdirAll(s.file(render.CertificateDir), dirMode))
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	err = errors.Join(
		s.writePEM(render.CSMSRootFile, s.cfg.Profile.CSMSRootCA),
		s.writePEM(certificateFile, s.cfg.Profile.Certificate),
		s.writePEM(keyFile, s.cfg.Profile.CertificateKey))
	if err != nil {
		return err
	}

	// The copy comes last. After a crash in between, the certificates are
	// still other ones.
	err = os.WriteFile(s.file(profileCertificates), []byte(want), fileMode)
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	return nil
}

// file returns the path of a file in the station folder.
func (s *Station) file(name string) string {
	return filepath.Join(s.cfg.Dir, name)
}

// writePEM writes a certificate or a key, if the profile has it. EVerest
// refuses an empty file.
func (s *Station) writePEM(name, text string) error {
	if text == "" {
		return nil
	}

	err := os.WriteFile(s.file(name), []byte(text), fileMode)
	if err != nil {
		return fmt.Errorf(wrapStation, err)
	}

	return nil
}
