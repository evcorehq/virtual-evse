// SPDX-License-Identifier: MIT

package container

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/evcorehq/virtual-evse/carsim"
	"github.com/evcorehq/virtual-evse/internal/remote"
	"github.com/evcorehq/virtual-evse/profile"
	"github.com/evcorehq/virtual-evse/station"
	"github.com/evcorehq/virtual-evse/vevseapi"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/durationpb"
)

// HostName is the name of this host inside a container.
const HostName = "host.docker.internal"

// ErrLoopbackCSMS is the error [New] wraps when the CSMS URL names this
// host as localhost: inside the container that is the container itself.
var ErrLoopbackCSMS = errors.New("the CSMS address is a loopback address, " +
	"which a container cannot reach; use " + HostName)

const (
	noneLeft     = 0
	dirMode      = 0o700
	wrapStart    = "container: start station %s: %w"
	wrapStop     = "container: stop station %s: %w"
	localhostTLD = ".localhost"
	localhost    = "localhost"
)

// DialFunc connects to the API of a container at address (host:port).
type DialFunc func(address string) (*grpc.ClientConn, error)

// Dial is the [DialFunc] for a container on this host. The API has no TLS
// and is published on the loopback only.
func Dial(address string) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(address,
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, fmt.Errorf("container: dial %s: %w", address, err)
	}

	return conn, nil
}

// Config is what a station in a container needs.
type Config struct {
	// Profile is the station profile. It must be valid, and its CSMS URL
	// must be reachable from a container.
	Profile profile.Profile
	// Demand is the power a newly plugged-in car draws.
	Demand carsim.Demand
	// DataDir is the absolute data folder of the server. The station
	// keeps its files in DataDir/Folder/<station id>.
	DataDir string
	// Folder is a folder inside DataDir, or empty.
	Folder string
	// Image is the virtual-evse image.
	Image string
	// User is the "uid:gid" that runs in the container and owns the
	// files. Empty means the user of the image, root.
	User string
	// Run runs the docker CLI. Use [Exec].
	Run Runner
	// Dial connects to the container. Use [Dial].
	Dial DialFunc
	// Relay lets NetworkDown cut the connection to the CSMS, as in
	// [station.Config].
	Relay bool
}

func (c Config) dir() string {
	return filepath.Join(c.DataDir, c.Folder, c.Profile.StationID)
}

func (c Config) validate() error {
	err := c.Profile.Validate()
	if err != nil {
		return fmt.Errorf("%w: %w", station.ErrInvalidConfig, err)
	}

	err = c.Demand.Validate()
	if err != nil {
		return fmt.Errorf("%w: %w", station.ErrInvalidConfig, err)
	}

	switch {
	case !filepath.IsAbs(c.DataDir):
		return fmt.Errorf("%w: DataDir %q is not absolute",
			station.ErrInvalidConfig, c.DataDir)
	case filepath.Dir(c.dir()) != filepath.Join(c.DataDir, c.Folder):
		return fmt.Errorf("%w: station id %q is not a folder name",
			station.ErrInvalidConfig, c.Profile.StationID)
	case c.Image == "", c.Run == nil, c.Dial == nil:
		return fmt.Errorf("%w: Image, Run and Dial are required",
			station.ErrInvalidConfig)
	case isLoopback(c.Profile.CSMSURL):
		return fmt.Errorf("%w: %w: %s", station.ErrInvalidConfig,
			ErrLoopbackCSMS, c.Profile.CSMSURL)
	default:
		return nil
	}
}

// isLoopback reports whether the host is this one. 0.0.0.0 and [::] reach the
// container itself too.
func isLoopback(csmsURL string) bool {
	parsed, err := url.Parse(csmsURL)
	if err != nil {
		return false // Profile.Validate reports it
	}

	// A dot at the end is the full form of the same name.
	host := strings.TrimSuffix(strings.ToLower(parsed.Hostname()), ".")
	addr := net.ParseIP(host)

	return host == localhost || strings.HasSuffix(host, localhostTLD) ||
		(addr != nil && (addr.IsLoopback() || addr.IsUnspecified()))
}

// Station is one charging station in its own container. Its methods are
// safe for concurrent use. PlugIn, Unplug, SetDemand, Pause, Resume,
// CarFault, RaiseFault, ClearFault, Faults, NetworkDown, DegradeNetwork,
// NetworkState, NetworkUp, PresentToken, Reboot, Events and Messages do what
// those of [station.Station] do; their error is [station.ErrNotRunning] or the
// gRPC status of the container.
type Station struct {
	*remote.Station

	cfg Config

	mu       sync.Mutex
	starting bool
	conn     *grpc.ClientConn
	// isLeft says that the container could not be removed.
	isLeft bool
}

// New checks the config and returns a stopped station.
func New(cfg Config) (*Station, error) {
	err := cfg.validate()
	if err != nil {
		return nil, err
	}

	vevse := &Station{
		Station: nil, cfg: cfg, mu: sync.Mutex{}, starting: false, conn: nil,
		isLeft: false,
	}
	vevse.Station = remote.New(cfg.Profile.StationID, vevse.client)

	return vevse, nil
}

// Start starts the container and the station in it. It returns once every
// EVSE is up. ctx bounds the whole start; a minute is enough for one
// station, and more when many start at once.
func (s *Station) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.conn != nil || s.starting || s.isLeft {
		s.mu.Unlock()

		return station.ErrRunning
	}

	s.starting = true
	s.mu.Unlock()

	conn, err := s.boot(ctx)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.starting = false
	s.conn = conn

	return err
}

// Stop powers the station off and removes its container. The station
// folder stays. The container goes away also when the station in it does not
// answer. When docker cannot remove it, Stop returns the error, and the next
// Stop tries again.
func (s *Station) Stop(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case s.conn != nil:
		// A station that does not stop is removed with its container.
		_, _ = vevseapi.NewStationServiceClient(s.conn).StopStation(ctx,
			&vevseapi.StopStationRequest{
				StationId: s.cfg.Profile.StationID,
			})
		_ = s.conn.Close()
		s.conn = nil
	case !s.isLeft:
		return station.ErrNotRunning
	default:
	}

	err := s.remove(ctx)
	s.isLeft = err != nil

	if err != nil {
		return fmt.Errorf(wrapStop, s.cfg.Profile.StationID, err)
	}

	return nil
}

// boot runs the container and starts the station in it. It leaves no
// container behind when it fails.
func (s *Station) boot(ctx context.Context) (*grpc.ClientConn, error) {
	stationID := s.cfg.Profile.StationID

	err := os.MkdirAll(s.cfg.dir(), dirMode)
	if err != nil {
		return nil, fmt.Errorf(wrapStart, stationID, err)
	}

	err = s.run(ctx)
	if err != nil {
		return nil, fmt.Errorf(wrapStart, stationID, err)
	}

	conn, err := s.startInside(ctx)
	if err != nil {
		_ = s.remove(ctx) // the start error is reported

		return nil, fmt.Errorf(wrapStart, stationID, err)
	}

	return conn, nil
}

// run runs the container. An earlier start can have left one that docker could
// not remove then: run removes it and tries once more.
func (s *Station) run(ctx context.Context) error {
	_, err := s.cfg.Run(ctx, docker, runArgs(s.cfg)...)
	if isNameTaken(err) && s.removeOld(ctx) {
		_, err = s.cfg.Run(ctx, docker, runArgs(s.cfg)...)
	}

	// docker run can create the container and then fail to start it. A name
	// that another container holds is not ours to remove.
	if err != nil && !isNameTaken(err) {
		_ = s.remove(ctx) // the start error is reported
	}

	return err
}

// removeOld removes the container of an earlier start of this station by this
// server. It returns false when there is none.
func (s *Station) removeOld(ctx context.Context) bool {
	removed, err := removeLabelled(ctx, s.cfg.Run,
		flagFilter, filterLabel+ownerLabel(s.cfg.DataDir),
		flagFilter, filterLabel+label(LabelStation, s.cfg.Profile.StationID))

	return err == nil && removed > noneLeft
}

func isNameTaken(err error) bool {
	return err != nil && strings.Contains(err.Error(), "is already in use")
}

func (s *Station) startInside(ctx context.Context) (*grpc.ClientConn, error) {
	address, err := s.cfg.Run(ctx, docker, "port",
		containerName(s.cfg.Profile.StationID), apiPort)
	if err != nil {
		return nil, err
	}

	conn, err := s.cfg.Dial(address)
	if err != nil {
		return nil, err
	}

	_, err = vevseapi.NewStationServiceClient(conn).StartStation(ctx,
		&vevseapi.StartStationRequest{
			Profile: profileOf(s.cfg.Profile),
			Demand:  remote.DemandOf(s.cfg.Demand),
			Relay:   s.cfg.Relay,
		}, grpc.WaitForReady(true))
	if err != nil {
		_ = conn.Close() // the start error is reported

		return nil, err //nolint:wrapcheck // keeps the gRPC status
	}

	return conn, nil
}

func (s *Station) remove(ctx context.Context) error {
	return removeOne(ctx, s.cfg.Run, containerName(s.cfg.Profile.StationID))
}

// client returns the API of the running station.
//
//nolint:ireturn // the generated client is an interface
func (s *Station) client() (vevseapi.StationServiceClient, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.conn == nil {
		return nil, station.ErrNotRunning
	}

	return vevseapi.NewStationServiceClient(s.conn), nil
}

// profileOf returns the profile as the API has it. Its numbers are valid,
// and small.
func profileOf(prof profile.Profile) *vevseapi.Profile {
	return &vevseapi.Profile{
		OcppVersion:       string(prof.OCPPVersion),
		StationId:         prof.StationID,
		CsmsUrl:           prof.CSMSURL,
		SecurityProfile:   int32(prof.SecurityProfile), //nolint:gosec // 0 to 3
		BasicAuthPassword: prof.BasicAuthPassword,
		Evses:             int32(prof.EVSEs), //nolint:gosec // see above
		ConnectorType:     prof.ConnectorType,
		MaxCurrentA:       prof.MaxCurrentA,
		Phases:            int32(prof.Phases), //nolint:gosec // see above
		DcPowerW:          prof.DCPowerW,
		DcVoltageV:        prof.DCVoltageV,
		Vendor:            prof.Vendor,
		Model:             prof.Model,
		FirmwareVersion:   prof.FirmwareVersion,
		MeterInterval:     durationpb.New(prof.MeterInterval),
		CsmsRootCa:        prof.CSMSRootCA,
		Certificate:       prof.Certificate,
		CertificateKey:    prof.CertificateKey,
		OrganizationName:  prof.OrganizationName,
		CountryName:       prof.CountryName,
	}
}
