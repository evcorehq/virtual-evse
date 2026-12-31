// SPDX-License-Identifier: MIT

package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
)

// The flags that name a PEM file.
const (
	flagRootCA         = "csms-root-ca"
	flagCertificate    = "certificate"
	flagCertificateKey = "certificate-key"
	flagStationCA      = "station-ca"
	flagStationCAKey   = "station-ca-key"
	flagEnrol          = "enrol"
	flagEnrolURL       = "enrol-csms-url"
)

// rootFlag adds the flag for the root of the CSMS.
func rootFlag(cmd *cobra.Command, path *string) {
	cmd.Flags().StringVar(path, flagRootCA, "",
		"PEM file with the root certificates that a station trusts for "+
			"the CSMS; without it a station trusts the public authorities")
}

// certificateFlags are the certificates of one station.
type certificateFlags struct {
	root, certificate, key string
}

func (c *certificateFlags) flags(cmd *cobra.Command) {
	rootFlag(cmd, &c.root)
	cmd.Flags().StringVar(&c.certificate, flagCertificate, "",
		"PEM file with the client certificate of the station, for "+
			"security profile 3")
	cmd.Flags().StringVar(&c.key, flagCertificateKey, "",
		"PEM file with the private key of --certificate, without a "+
			"passphrase")
	cmd.MarkFlagsRequiredTogether(flagCertificate, flagCertificateKey)
}

// read puts the content of the files in the profile, in place of what it has.
func (c *certificateFlags) read(prof *vevseapi.Profile) error {
	return errors.Join(
		readPEM(c.root, &prof.CsmsRootCa),
		readPEM(c.certificate, &prof.Certificate),
		readPEM(c.key, &prof.CertificateKey))
}

// readPEM reads a file into text. An empty path leaves text as it is. A file
// without content is an error: it would mean no certificate, and so the public
// authorities in place of the root.
func readPEM(path string, text *string) error {
	if path == "" {
		return nil
	}

	data, err := os.ReadFile(path) //nolint:gosec // the user's own file
	if err != nil {
		return fmt.Errorf("%w: %w", errUsage, err)
	}

	if string(data) == "" {
		return fmt.Errorf("%w: %s is empty", errUsage, path)
	}

	*text = string(data)

	return nil
}

// authorityFlags are the certificates of a fleet.
type authorityFlags struct {
	root, certificate, key string
}

func (a *authorityFlags) flags(cmd *cobra.Command) {
	rootFlag(cmd, &a.root)
	cmd.Flags().StringVar(&a.certificate, flagStationCA, "",
		"PEM file with a certificate authority that issues a client "+
			"certificate for each station, for security profile 3")
	cmd.Flags().StringVar(&a.key, flagStationCAKey, "",
		"PEM file with the private key of --station-ca, without a "+
			"passphrase")
}

// read puts the content of the files in the plan. The config file can have
// one of the flags, so only here it is clear that one is missing.
func (a *authorityFlags) read(req *vevseapi.StartFleetRequest) error {
	if (a.certificate == "") != (a.key == "") {
		return fmt.Errorf("%w: --%s and --%s go together", errUsage,
			flagStationCA, flagStationCAKey)
	}

	err := readPEM(a.root, &req.Profile.CsmsRootCa)
	if err != nil || a.certificate == "" {
		return err
	}

	req.StationCa = new(vevseapi.StationCA)

	return errors.Join(
		readPEM(a.certificate, &req.StationCa.Certificate),
		readPEM(a.key, &req.StationCa.Key))
}

// isPEM says whether the option is a PEM file.
func isPEM(name string) bool {
	return name == flagRootCA || name == flagStationCA ||
		name == flagStationCAKey
}

// enrolFlags let the CSMS sign the certificates of a fleet.
type enrolFlags struct {
	adapter, csmsURL string
}

func (e *enrolFlags) flags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&e.adapter, flagEnrol, "",
		"address of an Octane adapter, such as http://localhost:8100: it "+
			"registers each station, and the CSMS signs its certificate for "+
			"security profile 3")
	cmd.Flags().StringVar(&e.csmsURL, flagEnrolURL, "",
		"address of the CSMS for security profile 2, where the stations "+
			"of --enrol start; empty takes the one for profile 3")
}

// enrolment returns nil without the flags.
func (e *enrolFlags) enrolment() *vevseapi.Enrolment {
	if e.adapter == "" && e.csmsURL == "" {
		return nil
	}

	return &vevseapi.Enrolment{AdapterUrl: e.adapter, CsmsUrl: e.csmsURL}
}
