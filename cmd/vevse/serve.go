//go:build unix

// SPDX-License-Identifier: MIT

package main

import (
	"context"
	"fmt"
	"net"
	"path/filepath"
	"time"

	"github.com/evcorehq/virtual-evse/backend"
	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/server"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"github.com/spf13/cobra"
	"google.golang.org/grpc"
)

// wrapServe prefixes the errors of serve.
const wrapServe = "serve: %w"

// stopWait bounds how long serve waits for its stations to stop.
const stopWait = 30 * time.Second

// serveFlags are the flags of vevse serve.
type serveFlags struct {
	grpc    string
	dataDir string
	prefix  string
	broker  string
}

func newServe() *cobra.Command {
	flags := &serveFlags{grpc: "", dataDir: "", prefix: "", broker: ""}

	cmd := &cobra.Command{
		Use:   "serve",
		Short: "Run stations and serve the gRPC API",
		Long: "serve runs the stations with EVerest on this host (process " +
			"backend), one at a time, each in <data-dir>/<station id>, " +
			"and serves the gRPC API until it is stopped.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return serve(cmd.Context(), flags, cmd)
		},
	}

	cmd.Flags().StringVar(&flags.grpc, "grpc", "127.0.0.1:50051",
		"address of the gRPC API; the API has no TLS and no auth, so "+
			"an address off the loopback exposes the station controls "+
			"and each profile's basic_auth_password")
	cmd.Flags().StringVar(&flags.dataDir, "data-dir", "/var/lib/vevse",
		"folder that holds one folder per station")
	cmd.Flags().StringVar(&flags.prefix, "everest-prefix",
		backend.DefaultPrefix, "EVerest installation")
	cmd.Flags().StringVar(&flags.broker, "broker", backend.DefaultBroker,
		"MQTT broker program")

	return cmd
}

func serve(ctx context.Context, flags *serveFlags, cmd *cobra.Command) error {
	if !filepath.IsAbs(flags.dataDir) {
		return fmt.Errorf("%w: --data-dir %q is not absolute", errUsage,
			flags.dataDir)
	}

	runtime := &backend.Process{Prefix: flags.prefix, Broker: flags.broker}

	srv, err := server.New(server.Config{
		NewStation: func(
			prof profile.Profile,
			demand carsim.Demand,
		) (*station.Station, error) {
			dir, err := stationDir(flags.dataDir, prof.StationID)
			if err != nil {
				return nil, err
			}

			return station.New(station.Config{
				Profile:    prof,
				Dir:        dir,
				EVerestDir: "",
				Runtime:    runtime,
				Image:      "",
				Dial: station.DialBroker(backend.BrokerAddress,
					"vevse-"+prof.StationID),
				Demand: demand,
			})
		},
	})
	if err != nil {
		return fmt.Errorf(wrapServe, err)
	}

	var config net.ListenConfig

	listener, err := config.Listen(ctx, "tcp", flags.grpc)
	if err != nil {
		return fmt.Errorf(wrapServe, err)
	}

	grpcServer := grpc.NewServer()
	vevseapi.RegisterStationServiceServer(grpcServer, srv)

	_, _ = fmt.Fprintln(cmd.OutOrStdout(), "serving", listener.Addr())

	go func() {
		<-ctx.Done()
		grpcServer.GracefulStop()
	}()

	err = grpcServer.Serve(listener)
	if err != nil {
		return fmt.Errorf(wrapServe, err)
	}

	// Stop the stations even though ctx has ended.
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx),
		stopWait)
	defer cancel()

	return srv.StopAll(stopCtx) //nolint:wrapcheck // a gRPC status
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
