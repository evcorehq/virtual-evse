// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"os"

	"github.com/evcorehq/virtual-evse/internal/remote"
	"github.com/evcorehq/virtual-evse/pace"
	"github.com/evcorehq/virtual-evse/script"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
)

// The arguments of vevse run.
const (
	oneFile   = 1
	scriptArg = 0
)

// runFlags are the flags of vevse run.
type runFlags struct {
	target

	card  string
	speed int
}

// flags adds every flag except the station.
func (r *runFlags) flags(cmd *cobra.Command) {
	r.evseFlag(cmd)
	cmd.Flags().StringVar(&r.card, "id", "",
		"card of the token actions that name none")
	cmd.Flags().IntVar(&r.speed, "speed", pace.MinSpeed,
		"speed of the wait actions, 1 to 10")
}

func newRun(opts *options) *cobra.Command {
	var flags runFlags

	cmd := &cobra.Command{
		Use:   "run FILE",
		Short: "Run a script on a started station",
		Long: "run reads a script, one action per line, and runs it on a " +
			"started station. It stops at the first action that fails.\n\n" +
			"Actions: plug-in, unplug, token [ID [TYPE]], demand AMPERE " +
			"PHASES, pause, resume, car-fault, fault NAME, clear-fault " +
			"[NAME], network-down, network-degrade [delay=DURATION] " +
			"[rate=BYTES] [break-every=DURATION] [silent], network-up, " +
			"reboot, wait DURATION and wait-for EVENT DURATION. The network " +
			"actions need a station that started with --relay. vevse fault " +
			"kinds prints the faults.\n\n" +
			"--speed shortens the wait actions only. EVerest and the CSMS " +
			"keep real time.",
		Args: cobra.ExactArgs(oneFile),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runScript(cmd.Context(), opts, flags, args[scriptArg])
		},
	}
	flags.stationFlag(cmd)
	flags.flags(cmd)

	return cmd
}

func runScript(
	ctx context.Context,
	opts *options,
	flags runFlags,
	path string,
) error {
	clock, err := pace.New(flags.speed)
	if err != nil {
		return fmt.Errorf("%w: --speed: %w", errUsage, err)
	}

	steps, err := readScript(path)
	if err != nil {
		return err
	}

	client, closeConn, err := opts.client(ctx)
	if err != nil {
		return err
	}
	defer closeConn()

	err = steps.Run(ctx, script.Config{
		Station: remote.New(flags.station,
			func() (vevseapi.StationServiceClient, error) {
				return client, nil
			}),
		EVSE:  int(flags.evse),
		Card:  flags.card,
		Clock: clock,
		Before: func(step script.Step) {
			_ = opts.print( // a closed output does not stop the script
				fmt.Sprintf("%s line %d: %s", flags.station, step.Line, step),
				map[string]any{
					"station": flags.station, "line": step.Line,
					"step": step.String(),
				})
		},
	})
	if err != nil {
		return fmt.Errorf("%w: %s: %w", errFailed, path, err)
	}

	return opts.done("ran "+path+" on", flags.station)
}

func readScript(path string) (script.Script, error) {
	file, err := os.Open(path) //nolint:gosec // the user's own file
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errUsage, err)
	}

	defer func() { _ = file.Close() }() // it was only read

	steps, err := script.Parse(file)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", errUsage, path, err)
	}

	return steps, nil
}
