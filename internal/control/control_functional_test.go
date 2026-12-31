//go:build !unit && !integration

// SPDX-License-Identifier: MIT

package control_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/virtual-evse/internal/control"
	"github.com/evcorehq/virtual-evse/profile"
)

const password = "0123456789abcdef"

func station(version profile.Version) profile.Profile {
	//nolint:exhaustruct_v5 // the client reads no more
	return profile.Profile{
		OCPPVersion: version, StationID: "cp*01",
		SecurityProfile:   profile.SecurityProfileTLS,
		BasicAuthPassword: password, OrganizationName: "evcore",
	}
}

// adapter serves one answer, and returns what it was asked.
func adapter(
	t *testing.T, status int, answer string,
) (*control.Client, *string) {
	t.Helper()

	asked := new(string)
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			*asked = r.Method + " " + r.URL.RequestURI() + " " + string(body)

			w.WriteHeader(status)
			_, _ = io.WriteString(w, answer)
		}))
	t.Cleanup(server.Close)

	client, err := control.New(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	return client, asked
}

func TestRegister(t *testing.T) {
	t.Parallel()

	const (
		hexadecimal = "30313233343536373839616263646566"
		made        = "made by the CSMS"
	)

	for name, test := range map[string]struct {
		version            profile.Version
		status             int
		answer, sent, want string
	}{
		"1.6": {
			profile.OCPP16, http.StatusNoContent, "", hexadecimal, password,
		},
		"2.0.1": {
			profile.OCPP201, http.StatusNoContent, "", password, password,
		},
		"1.6, password of the CSMS": {
			profile.OCPP16, http.StatusOK,
			`{"basicAuthPassword":"6d616465206279207468652043534d53"}`,
			hexadecimal, made,
		},
		"2.1, password of the CSMS": {
			profile.OCPP21, http.StatusOK,
			`{"basicAuthPassword":"` + made + `"}`, password, made,
		},
	} {
		client, asked := adapter(t, test.status, test.answer)

		got, err := client.Register(t.Context(), station(test.version))
		if err != nil || got != test.want {
			t.Errorf("%s: got %q, %v, want %q", name, got, err, test.want)
		}

		want := `PUT /v1/stations/cp%2A01 {"ocppVersion":"` +
			string(test.version) + `","securityProfile":2,` +
			`"basicAuthPassword":"` + test.sent + `",` +
			`"serialNumber":"cp*01","organizationName":"evcore"}`
		if *asked != want {
			t.Errorf("%s: asked\n%s\nwant\n%s", name, *asked, want)
		}
	}
}

func TestRegister_wrongAnswer(t *testing.T) {
	t.Parallel()

	for _, answer := range []string{"{", `{"basicAuthPassword":"xyz"}`} {
		client, _ := adapter(t, http.StatusOK, answer)

		_, err := client.Register(t.Context(), station(profile.OCPP16))
		if err == nil {
			t.Errorf("%s: no error", answer)
		}
	}
}

// A redirect would send the password to an address that nobody named.
func TestRegister_redirect(t *testing.T) {
	t.Parallel()

	var asked []string

	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Path)

			http.Redirect(w, r, "/other", http.StatusTemporaryRedirect)
		}))
	t.Cleanup(server.Close)

	client, err := control.New(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	_, err = client.Register(t.Context(), station(profile.OCPP201))
	if !errors.Is(err, control.ErrRefused) ||
		slices.Contains(asked, "/other") {
		t.Errorf("got %v after requests to %v, want ErrRefused", err, asked)
	}
}

func TestCommand(t *testing.T) {
	t.Parallel()

	client, asked := adapter(t, http.StatusAccepted, "")

	err := client.Command(t.Context(), station(profile.OCPP201), "Reset",
		map[string]string{"type": "Immediate"})
	if err != nil {
		t.Fatal(err)
	}

	const want = `POST /v1/stations/cp%2A01/commands/Reset?ocppVersion=` +
		`2.0.1 {"type":"Immediate"}`
	if *asked != want {
		t.Errorf("asked\n%s\nwant\n%s", *asked, want)
	}
}

// The error has the code and the text of the adapter.
func TestCommand_refused(t *testing.T) {
	t.Parallel()

	for answer, want := range map[string]string{
		`{"error":"not_supported","message":"no Reset"}`: "not_supported: " +
			"no Reset",
		"<html>": "501 Not Implemented",
	} {
		client, _ := adapter(t, http.StatusNotImplemented, answer)

		err := client.Command(t.Context(), station(profile.OCPP21), "Reset",
			nil)
		if !errors.Is(err, control.ErrRefused) ||
			!strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %s", err, want)
		}
	}
}

func TestNew_wrongAddress(t *testing.T) {
	t.Parallel()

	for _, address := range []string{
		"", "localhost:8100", "ws://localhost", "http://", "http://[",
	} {
		_, err := control.New(address)
		if !errors.Is(err, control.ErrInvalidAddress) {
			t.Errorf("%q: got %v, want ErrInvalidAddress", address, err)
		}
	}
}
