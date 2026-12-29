// SPDX-License-Identifier: MIT

package main

import (
	"encoding/json"
	"fmt"

	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
)

// messageJSON is one OCPP-J message in JSON output.
type messageJSON struct {
	Time string `json:"time,omitempty"`
	Sent bool   `json:"sent"`
	// Message is the message, or a string with its text when it is no JSON.
	Message any `json:"message"`
}

func newMessagesCmd(opts *options) *cobra.Command {
	var where target

	cmd := &cobra.Command{
		Use:   "messages",
		Short: "Print the OCPP messages of a station until stopped",
		Long: "messages prints every OCPP-J message since the station " +
			"started, then each new one: > for a message the station " +
			"sent, < for one it received.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			client, closeConn, err := opts.client(cmd.Context())
			if err != nil {
				return err
			}
			defer closeConn()

			stream, err := client.WatchMessages(cmd.Context(),
				&vevseapi.WatchMessagesRequest{StationId: where.station})
			if err != nil {
				return err //nolint:wrapcheck // keeps the gRPC status
			}

			return printStream(cmd.Context(), stream.Recv,
				func(msg *vevseapi.WatchMessagesResponse) error {
					return printMessage(opts, msg)
				})
		},
	}
	where.stationFlag(cmd)

	return cmd
}

func printMessage(opts *options, msg *vevseapi.WatchMessagesResponse) error {
	stamp := timeText(msg.GetTime())

	direction := "<"
	if msg.GetSent() {
		direction = ">"
	}

	// A text that is no JSON, which a CSMS can send too, becomes a string.
	var message any = msg.GetText()
	if json.Valid([]byte(msg.GetText())) {
		message = json.RawMessage(msg.GetText())
	}

	return opts.print(
		fmt.Sprintf("%s %s %s", stamp, direction, msg.GetText()),
		messageJSON{Time: stamp, Sent: msg.GetSent(), Message: message})
}
