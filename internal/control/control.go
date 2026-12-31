// SPDX-License-Identifier: MIT

// Package control is a client of the Octane control contract, version 1: the
// HTTP API of an adapter that does the steps of an operator in one CSMS. See
// https://evcorehq.github.io/octane/control-contract/v1/openapi.yaml.
package control

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/evcorehq/virtual-evse/profile"
)

var (
	// ErrInvalidAddress is the error for an address that is not one of HTTP.
	ErrInvalidAddress = errors.New("the address of an adapter is an HTTP " +
		"URL with a host")
	// ErrRefused is the error for each answer that is not a success.
	ErrRefused = errors.New("the adapter refused")
)

const (
	// answerLimit bounds a call. The contract gives an adapter 10 seconds.
	answerLimit = 10 * time.Second
	maxAnswer   = 1 << 16 // bytes
	wrapCall    = "adapter: %w"
)

// Client calls one adapter. Make one with [New]. It is safe for concurrent
// use.
type Client struct {
	address *url.URL
	http    *http.Client
}

// New returns a client of the adapter at the address, such as
// http://localhost:8100. Its error is [ErrInvalidAddress].
func New(address string) (*Client, error) {
	parsed, err := url.Parse(address)
	if err != nil || parsed.Host == "" ||
		parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("%w, not %q", ErrInvalidAddress, address)
	}

	return &Client{
		address: parsed,
		//nolint:exhaustruct_v5 // the defaults
		http: &http.Client{
			Timeout: answerLimit,
			// The contract has no redirects. One could send the password of
			// a station to another host, or without TLS.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// station is the body of registerStation.
type station struct {
	OCPPVersion       string `json:"ocppVersion"`
	SecurityProfile   int    `json:"securityProfile"`
	BasicAuthPassword string `json:"basicAuthPassword,omitempty"`
	SerialNumber      string `json:"serialNumber,omitempty"`
	OrganizationName  string `json:"organizationName,omitempty"`
}

// Register makes the station known to the CSMS, with the names that its
// certificate will have. It returns the password that the station must use:
// the one of the profile, or one that the CSMS made.
func (c *Client) Register(
	ctx context.Context, prof profile.Profile,
) (string, error) {
	body := station{
		OCPPVersion:       string(prof.OCPPVersion),
		SecurityProfile:   prof.SecurityProfile,
		BasicAuthPassword: prof.BasicAuthPassword,
		SerialNumber:      prof.SerialNumber(),
		OrganizationName:  prof.OrganizationName,
	}
	// OCPP 1.6 configures the password as hexadecimal digits (Security
	// Whitepaper, AuthorizationKey).
	isHex := prof.OCPPVersion == profile.OCPP16
	if isHex {
		body.BasicAuthPassword = hex.EncodeToString(
			[]byte(prof.BasicAuthPassword))
	}

	answer, err := c.call(ctx, http.MethodPut,
		c.address.JoinPath("v1", "stations", url.PathEscape(prof.StationID)),
		body)
	if err != nil || string(answer) == "" {
		return prof.BasicAuthPassword, err
	}

	var made station

	err = json.Unmarshal(answer, &made)
	if err != nil {
		return "", fmt.Errorf(wrapCall, err)
	}

	if !isHex {
		return made.BasicAuthPassword, nil
	}

	password, err := hex.DecodeString(made.BasicAuthPassword)
	if err != nil {
		return "", fmt.Errorf(wrapCall, err)
	}

	return string(password), nil
}

// Command asks the CSMS to send a request to the station. The answer of the
// station does not come here.
func (c *Client) Command(
	ctx context.Context, prof profile.Profile, action string, payload any,
) error {
	target := c.address.JoinPath("v1", "stations",
		url.PathEscape(prof.StationID), "commands", url.PathEscape(action))
	target.RawQuery = url.Values{
		"ocppVersion": {string(prof.OCPPVersion)},
	}.Encode()

	_, err := c.call(ctx, http.MethodPost, target, payload)

	return err
}

func (c *Client) call(
	ctx context.Context, method string, target *url.URL, body any,
) ([]byte, error) {
	data, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf(wrapCall, err)
	}

	req, err := http.NewRequestWithContext(ctx, method, target.String(),
		bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf(wrapCall, err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf(wrapCall, err)
	}

	defer func() { _ = resp.Body.Close() }()

	answer, err := io.ReadAll(io.LimitReader(resp.Body, maxAnswer))
	if err != nil {
		return nil, fmt.Errorf(wrapCall, err)
	}

	if resp.StatusCode < http.StatusOK ||
		resp.StatusCode >= http.StatusMultipleChoices {
		return nil, refusal(resp.Status, answer)
	}

	return bytes.TrimSpace(answer), nil
}

// refusal names the error code and the text of the adapter.
func refusal(status string, answer []byte) error {
	var problem struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}

	err := json.Unmarshal(answer, &problem)
	if err != nil || problem.Error == "" {
		return fmt.Errorf("%w: %s", ErrRefused, status)
	}

	return fmt.Errorf("%w: %s: %s", ErrRefused, problem.Error,
		problem.Message)
}
