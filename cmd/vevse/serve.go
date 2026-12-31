//go:build unix

// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/container"
	"github.com/evcorehq/virtual-evse/machine"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

// wrapServe wraps errFailed and an error of serve.
const wrapServe = "%w: serve: %w"

// stopWait bounds how long serve waits for its stations to stop, sweepWait
// how long it then takes to remove containers that are left, and callsWait
// how long it waits for running calls, such as an open event stream, before
// it ends them.
const (
	stopWait  = 2 * time.Minute
	sweepWait = 30 * time.Second
	callsWait = 5 * time.Second
)

// The values of --backend (ADR 0005, ADR 0015).
const (
	backendProcess = "process"
	backendDocker  = "docker"
)

// serveFlags are the flags of vevse serve.
type serveFlags struct {
	grpc    string
	dataDir string
	prefix  string
	broker  string
	backend string
	image   string
}

func newServe(opts *options) *cobra.Command {
	flags := &serveFlags{
		grpc: "", dataDir: "", prefix: "", broker: "", backend: "", image: "",
	}

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run stations and serve the gRPC API",
		Long: "serve runs the stations, each in <data-dir>/<station id>, " +
			"and serves the gRPC API until it is stopped. The process " +
			"backend runs EVerest on this host, one station at a time. " +
			"The docker backend runs each station in a container of its " +
			"own, many at a time; its data folder belongs to one server.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return serve(cmd.Context(), flags, opts)
		},
	}

	cmd.Flags().StringVar(&flags.grpc, "grpc", defaultServer,
		"address of the gRPC API; the API has no TLS and no auth, so "+
			"an address off the loopback exposes the station controls "+
			"and the password and the key of each station")
	cmd.Flags().StringVar(&flags.dataDir, "data-dir", "/var/lib/vevse",
		"folder that holds one folder per station")
	cmd.Flags().StringVar(&flags.prefix, "everest-prefix",
		backend.DefaultPrefix, "EVerest installation of the process backend")
	cmd.Flags().StringVar(&flags.broker, "broker", backend.DefaultBroker,
		"MQTT broker program of the process backend")
	cmd.Flags().StringVar(&flags.backend, "backend", backendProcess,
		"where stations run: process or docker")
	cmd.Flags().StringVar(&flags.image, "image", imageOf(version()),
		"virtual-evse image of the docker backend")

	return cmd
}

// check finds the mistakes in the command line that no other part reports as
// one.
func (f *serveFlags) check(ctx context.Context) error {
	if !filepath.IsAbs(f.dataDir) {
		return fmt.Errorf("%w: --data-dir %q is not absolute", errUsage,
			f.dataDir)
	}

	_, port, err := net.SplitHostPort(f.grpc)
	if err == nil {
		_, err = net.DefaultResolver.LookupPort(ctx, "tcp", port)
	}

	if err != nil {
		return fmt.Errorf("%w: --grpc %q: %w", errUsage, f.grpc, err)
	}

	return nil
}

func serve(ctx context.Context, flags *serveFlags, opts *options) error {
	err := flags.check(ctx)
	if err != nil {
		return err
	}

	newStation, err := flags.newStation()
	if err != nil {
		return err
	}

	srv, err := server.New(server.Config{
		NewStation: newStation, Machine: flags.machine(),
	})
	if err != nil {
		return fmt.Errorf(wrapServe, errFailed, err)
	}

	listener, err := flags.listen(ctx)
	if err != nil {
		return fmt.Errorf(wrapServe, errFailed, err)
	}

	// A call that starts a station cleans up after itself, so Stop waits
	// for the running calls.
	grpcServer := grpc.NewServer(grpc.WaitForHandlers(true))
	vevseapi.RegisterStationServiceServer(grpcServer, srv)
	vevseapi.RegisterFleetServiceServer(grpcServer, srv)

	address := listener.Addr().String()
	_ = opts.print("serving "+address, map[string]string{ // nobody reads it
		resultKey: resultOK, resultAction: "serving", "address": address,
	})

	go stopServer(ctx, grpcServer)

	// A signal right after the start can stop the server before it serves.
	// That is a normal end too, and the containers still need the clean-up.
	err = grpcServer.Serve(listener)
	if err != nil && !errors.Is(err, grpc.ErrServerStopped) {
		return fmt.Errorf(wrapServe, errFailed, err)
	}

	err = cleanUp(ctx, srv.StopAll, flags.sweep)
	if err != nil {
		return fmt.Errorf(wrapServe, errFailed, err)
	}

	return nil
}

// cleanUp stops the stations even though ctx has ended, and then removes the
// containers that are left. The second part has a time of its own, because a
// station that hangs uses up all the time of the first.
func cleanUp(
	ctx context.Context,
	stop, sweep func(context.Context) error,
) error {
	ctx = context.WithoutCancel(ctx)

	stopCtx, cancelStop := context.WithTimeout(ctx, stopWait)
	defer cancelStop()

	err := stop(stopCtx)

	sweepCtx, cancelSweep := context.WithTimeout(ctx, sweepWait)
	defer cancelSweep()

	return errors.Join(err, sweep(sweepCtx))
}

// sweep removes the containers of the docker backend, also that of the meter.
func (f *serveFlags) sweep(ctx context.Context) error {
	if f.backend != backendDocker {
		return nil
	}

	//nolint:wrapcheck // serve wraps it
	return container.Sweep(ctx, container.Exec, f.dataDir)
}

// listen opens the gRPC address. With the docker backend it then removes
// the containers of a server that crashed: the address is ours, so no other
// server uses it with this folder.
func (f *serveFlags) listen(ctx context.Context) (net.Listener, error) {
	var config net.ListenConfig

	listener, err := config.Listen(ctx, "tcp", f.grpc)
	if err != nil {
		return nil, err //nolint:wrapcheck // serve wraps it
	}

	err = f.sweep(ctx)
	if err != nil {
		_ = listener.Close() // the sweep error is reported

		return nil, err
	}

	return listener, nil
}

// stopServer waits for ctx, then lets the running calls end for callsWait
// and ends the rest.
func stopServer(ctx context.Context, grpcServer *grpc.Server) {
	<-ctx.Done()

	timer := time.AfterFunc(callsWait, grpcServer.Stop)
	defer timer.Stop()

	grpcServer.GracefulStop()
}

// machine returns the meter of the machine that runs the containers. The
// process backend runs one station, so it needs none.
func (f *serveFlags) machine() func(context.Context) (machine.Load, error) {
	if f.backend != backendDocker {
		return nil
	}

	return machine.NewMeter(container.ReadMachine(container.Exec, f.image,
		f.dataDir)).Load
}

// newStation returns the station factory of the chosen backend.
func (f *serveFlags) newStation() (server.NewStationFunc, error) {
	switch f.backend {
	case backendProcess:
		return f.processStation(), nil
	case backendDocker:
		return f.dockerStation, nil
	default:
		return nil, fmt.Errorf("%w: --backend %q is not %s or %s", errUsage,
			f.backend, backendProcess, backendDocker)
	}
}

// processStation returns a factory of stations that run on this host.
func (f *serveFlags) processStation() server.NewStationFunc {
	runtime := &backend.Process{Prefix: f.prefix, Broker: f.broker}

	return func(setup server.Setup) (server.Station, error) {
		stationID := setup.Profile.StationID

		dir, err := stationDir(filepath.Join(f.dataDir, setup.Folder),
			stationID)
		if err != nil {
			return nil, err
		}

		vevse, err := station.New(station.Config{
			Profile:    setup.Profile,
			Dir:        dir,
			EVerestDir: "",
			Runtime:    runtime,
			Dial: station.DialBroker(backend.BrokerAddress,
				"vevse-"+stationID),
			Demand: setup.Demand,
			Relay:  setup.Relay,
		})
		if err != nil {
			return nil, err //nolint:wrapcheck // server maps the error
		}

		return vevse, nil
	}
}

// dockerStation builds a station that runs in a container.
//
//nolint:ireturn // server.NewStationFunc returns the interface
func (f *serveFlags) dockerStation(
	setup server.Setup,
) (server.Station, error) {
	vevse, err := container.New(container.Config{
		Profile: setup.Profile,
		Demand:  setup.Demand,
		DataDir: f.dataDir,
		Folder:  setup.Folder,
		Image:   f.image,
		User:    fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid()),
		Run:     container.Exec,
		Dial:    container.Dial,
		Relay:   setup.Relay,
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // server maps the error
	}

	return vevse, nil
}

// stationDir returns the folder of the station id under dataDir. It
// refuses an id that is not a single folder name inside dataDir, such as
// "." or "..", which the station identity allows (identifierString).
func stationDir(dataDir, stationID string) (string, error) {
	dir := filepath.Join(dataDir, stationID)
	if filepath.Dir(dir) != filepath.Clean(dataDir) {
		return "", fmt.Errorf("%w: station id %q is not a folder name",
			station.ErrInvalidConfig, stationID)
	}

	return dir, nil
}
