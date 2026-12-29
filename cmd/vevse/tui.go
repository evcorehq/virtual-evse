// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/evcorehq/virtual-evse/internal/tui"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"google.golang.org/grpc"
)

func newTUI(opts *options) *cobra.Command {
	var plan planFlags

	cmd := &cobra.Command{
		Use:   "tui",
		Short: "Show and drive the fleet of a server in the terminal",
		Long: "tui shows the fleet of vevse serve, starts and stops it, " +
			"and does actions by hand. Press ? for the keys. The flags " +
			"fill the form that starts a fleet. The fleet goes on after " +
			"you quit.",
		Args: cobra.NoArgs,
	}
	plan.all(cmd, noEnd)
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		conn, closeConn, err := opts.connect(cmd.Context())
		if err != nil {
			return err
		}
		defer closeConn()

		return showTUI(cmd.Context(), tuiConfig(conn, opts.address(),
			cmd.LocalNonPersistentFlags(), &plan))
	}

	return cmd
}

// tuiConfig makes the form from the flags of a fleet, so the terminal
// interface and the commands use the same words and defaults.
func tuiConfig(
	conn grpc.ClientConnInterface,
	address string,
	flags *pflag.FlagSet,
	plan *planFlags,
) tui.Config {
	var fields []tui.Field

	flags.VisitAll(func(flag *pflag.Flag) {
		switch flag.Name {
		case "help", flagConfig:
		default:
			fields = append(fields, tui.Field{
				Label: flag.Name, Hint: flag.Usage,
				Value: flag.Value.String(),
			})
		}
	})

	return tui.Config{
		Fleets:   vevseapi.NewFleetServiceClient(conn),
		Stations: vevseapi.NewStationServiceClient(conn),
		Server:   address,
		Fields:   fields,
		Plan: func(values []string) (*vevseapi.StartFleetRequest, error) {
			for index, value := range values {
				err := flags.Set(fields[index].Label, value)
				if err != nil {
					return nil, fmt.Errorf("%w: %w", errUsage, err)
				}
			}

			return plan.request()
		},
	}
}

// showTUI shows the terminal interface until the user quits or ctx ends.
// Tests pass options that replace the terminal.
func showTUI(
	ctx context.Context,
	cfg tui.Config,
	options ...tea.ProgramOption,
) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	program := tea.NewProgram(tui.NewModel(ctx, cfg), options...)

	// The program restores the terminal before it ends.
	go func() {
		<-ctx.Done()
		program.Quit()
	}()

	_, err := program.Run()
	if err != nil {
		return fmt.Errorf("%w: terminal: %w", errFailed, err)
	}

	return nil
}
