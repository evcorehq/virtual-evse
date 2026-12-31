// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"charm.land/fang/v2"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

// Exit codes.
const (
	exitOK          = 0
	exitRefused     = 1
	exitUsage       = 2
	exitUnreachable = 3
)

// The keys of the JSON output of an action, and its result.
const (
	resultKey    = "result"
	resultAction = "action"
	resultOK     = "ok"
)

// Output formats.
const (
	outputText = "text"
	outputJSON = "json"
)

// wrapEncode wraps errFailed and the error of an encoder.
const wrapEncode = "%w: encode output: %w"

const (
	defaultServer = "127.0.0.1:50051"
	serverEnv     = "VEVSE_SERVER"
)

// errUsage marks a wrong command line.
var errUsage = errors.New("usage")

// errVersion means the server speaks another API version.
var errVersion = errors.New("server speaks another API version")

// errFailed means that the command line is right, but the command could not
// do its work: a script did not run to its end, a fleet has failed sessions,
// or this host refused something.
var errFailed = errors.New("failed")

// options are the global flags.
type options struct {
	server string
	output string
	out    io.Writer
}

// run runs the command line and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	opts := &options{server: "", output: outputText, out: stdout}
	root := newRoot(opts)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)

	ctx, stop := signal.NotifyContext(context.Background(),
		stopSignals()...)
	defer stop()

	err := fang.Execute(ctx, root, fang.WithVersion(version()),
		fang.WithErrorHandler(printError))
	if err == nil {
		return exitOK
	}

	return exitCode(err)
}

// stopSignals returns the signals that end a command in an orderly way. A
// closed terminal sends SIGHUP, unless nohup made this process ignore it.
func stopSignals() []os.Signal {
	signals := []os.Signal{os.Interrupt, syscall.SIGTERM}
	if !signal.Ignored(syscall.SIGHUP) {
		signals = append(signals, syscall.SIGHUP)
	}

	return signals
}

// printError writes an error on one line, so that a program can read it.
func printError(out io.Writer, styles fang.Styles, err error) {
	_, _ = fmt.Fprintln(out, // stderr is all we have
		styles.Program.Name.UnsetPadding().Render("vevse:"), err)
}

func exitCode(err error) int {
	switch {
	case errors.Is(err, errVersion):
		return exitUnreachable
	case errors.Is(err, errUsage):
		return exitUsage
	}

	if errors.Is(err, errFailed) && status.Code(err) != codes.Unavailable {
		return exitRefused
	}

	grpcStatus, ok := status.FromError(err)
	if !ok {
		return exitUsage // cobra's own errors: unknown command or flag
	}

	if grpcStatus.Code() == codes.Unavailable {
		return exitUnreachable
	}

	return exitRefused
}

func newRoot(opts *options) *cobra.Command {
	root := &cobra.Command{
		Use:           "vevse",
		Short:         "Virtual EVSE: charging stations driven by EVerest",
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRunE: func(*cobra.Command, []string) error {
			return opts.checkOutput()
		},
		RunE: printHelp, // cobra checks no flag of a command without it
	}

	root.PersistentFlags().StringVar(&opts.server, "server", "",
		"address of vevse serve (default $"+serverEnv+" or "+
			defaultServer+")")
	root.PersistentFlags().StringVar(&opts.output, "output", outputText,
		"output format: text or json")

	root.AddCommand(newServe(opts), newVersion(opts), newCACmd(opts),
		newStationCmd(opts), newNetworkCmd(opts), newChargerCmd(opts),
		newFaultCmd(opts),
		newEVSECmd(opts), newTokenCmd(opts), newEventsCmd(opts),
		newRun(opts), newMessagesCmd(opts), newFleetCmd(opts),
		newTUI(opts))

	return root
}

// newGroup returns a command that only holds others. Alone it prints its
// help. A subcommand that it does not have is a wrong command line, which
// cobra checks only for a command that runs.
func newGroup(use, short, long string) *cobra.Command {
	return &cobra.Command{
		Use: use, Short: short, Long: long, Args: cobra.NoArgs,
		RunE: printHelp,
	}
}

func printHelp(cmd *cobra.Command, _ []string) error {
	return cmd.Help() //nolint:wrapcheck // it can only fail to write
}

func (o *options) checkOutput() error {
	if o.output != outputText && o.output != outputJSON {
		return fmt.Errorf("%w: --output %q is not text or json", errUsage,
			o.output)
	}

	return nil
}

// address returns the server address from the flag, the environment or
// the default.
func (o *options) address() string {
	if o.server != "" {
		return o.server
	}

	if env := os.Getenv(serverEnv); env != "" {
		return env
	}

	return defaultServer
}

// client returns the station API of the server. The caller calls the
// returned close function.
//
//nolint:ireturn // the generated client is an interface
func (o *options) client(
	ctx context.Context,
) (vevseapi.StationServiceClient, func(), error) {
	conn, closeConn, err := o.connect(ctx)
	if err != nil {
		return nil, nil, err
	}

	return vevseapi.NewStationServiceClient(conn), closeConn, nil
}

// connect connects to the server and checks its API version. The caller
// calls the returned close function.
func (o *options) connect(
	ctx context.Context,
) (*grpc.ClientConn, func(), error) {
	conn, err := grpc.NewClient(o.address(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, nil, fmt.Errorf("%w: %w", errUsage, err)
	}

	closeConn := func() { _ = conn.Close() } // nothing to do on failure

	version, err := vevseapi.NewStationServiceClient(conn).GetVersion(ctx,
		&vevseapi.GetVersionRequest{})
	if err != nil {
		closeConn()

		return nil, nil, err //nolint:wrapcheck // keeps the gRPC status
	}

	if version.GetApiVersion() != server.APIVersion {
		closeConn()

		return nil, nil, fmt.Errorf("%w: %s, this client %s", errVersion,
			version.GetApiVersion(), server.APIVersion)
	}

	return conn, closeConn, nil
}

// print writes a result: text as is, or a JSON object.
func (o *options) print(text string, value any) error {
	if o.output == outputJSON {
		data, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf(wrapEncode, errFailed, err)
		}

		text = string(data)
	}

	_, err := fmt.Fprintln(o.out, text)
	if err != nil {
		return fmt.Errorf("%w: write output: %w", errFailed, err)
	}

	return nil
}

// done reports a successful action.
func (o *options) done(action, stationID string) error {
	return o.print(action+" "+stationID, map[string]string{
		resultKey: resultOK, resultAction: action, "station": stationID,
	})
}

func newVersion(opts *options) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the API version of the client and of the server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, closeConn, err := opts.client(cmd.Context())
			if err != nil {
				return err
			}
			defer closeConn()

			return opts.print("api "+server.APIVersion,
				map[string]string{"api_version": server.APIVersion})
		},
	}
}
