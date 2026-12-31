//go:build unix

// SPDX-License-Identifier: MIT

package backend

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	"time"

	"github.com/evcorehq/virtual-evse/render"
)

// Defaults of the process backend.
const (
	// DefaultPrefix is where the virtual-evse image installs EVerest.
	DefaultPrefix = "/opt/everest"
	// BrokerAddress is the MQTT broker that the process backend starts,
	// and the EVerest default broker.
	BrokerAddress = "127.0.0.1:1883"
	// ManagerLog and BrokerLog are the log files the process backend
	// writes in the station folder.
	ManagerLog = "everest.log"
	BrokerLog  = "broker.log"
	// DefaultBroker is the broker program of the virtual-evse image.
	DefaultBroker = "mosquitto" //nolint:misspell // the program name
)

const (
	wrapStart   = "start station %s: %w"
	noEnv       = 0
	brokerPort  = "1883"
	logMode     = 0o600
	fileMode    = 0o600
	dirMode     = 0o700
	brokerRetry = 100 * time.Millisecond
)

// Process is the process backend: the MQTT broker and the EVerest manager
// run as child processes of this program, with the station folder as the
// working directory (ADR 0005). It runs one station at a time, because
// EVerest uses the broker at [BrokerAddress]. Use it on Linux with
// EVerest installed, and inside the virtual-evse image.
//
// The zero value uses [DefaultPrefix] and the broker program on PATH. A
// Process must not be copied after first use.
type Process struct {
	// Prefix is the EVerest installation. Empty means [DefaultPrefix].
	Prefix string
	// Broker is the MQTT broker program, which must take "-p port". Empty
	// means [DefaultBroker].
	Broker string

	mu       sync.Mutex
	name     string
	children []*child
}

// child is a started program and a channel that closes when it exits.
type child struct {
	cmd    *exec.Cmd
	exited chan struct{}
}

var _ Runtime = (*Process)(nil)

// Start makes the device model of an OCPP 2.0.1 or 2.1 station
// ([render.ComponentConfig]) from the one in Prefix, starts the broker, waits
// until it accepts connections, then starts the manager with
// ConfigDir/config.yaml. Before that it makes the Links, which stay until the
// network of the container or the host ends. Env is added to the manager's
// environment.
func (p *Process) Start(ctx context.Context, station Station) error {
	switch {
	case station.Name == "":
		return fmt.Errorf("%w: empty Name", ErrInvalidStation)
	case !filepath.IsAbs(station.ConfigDir):
		return fmt.Errorf("%w: ConfigDir %q is not absolute",
			ErrInvalidStation, station.ConfigDir)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if p.children != nil {
		return fmt.Errorf(wrapStart, station.Name, ErrStationExists)
	}

	err := p.prepare(ctx, station)
	if err != nil {
		return fmt.Errorf(wrapStart, station.Name, err)
	}

	broker, err := p.startBroker(ctx, station.ConfigDir)
	if err != nil {
		return fmt.Errorf(wrapStart, station.Name, err)
	}

	manager, err := p.startManager(station)
	if err != nil {
		broker.kill()

		return fmt.Errorf(wrapStart, station.Name, err)
	}

	p.name = station.Name
	p.children = []*child{manager, broker}

	if station.OnExit != nil {
		go p.watch(manager, station.OnExit)
	}

	return nil
}

// Stop ends the manager and its modules, then the broker. It sends
// SIGTERM to each process group and SIGKILL when ctx ends first.
func (p *Process) Stop(ctx context.Context, name string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.children == nil || name != p.name {
		return fmt.Errorf("stop station %s: %w", name, ErrNoStation)
	}

	for _, running := range p.children {
		running.terminate(ctx)
	}

	p.name = ""
	p.children = nil

	return nil
}

// prepare checks and makes what EVerest needs before it starts.
func (p *Process) prepare(ctx context.Context, station Station) error {
	err := checkProxy(ctx, station.Env)
	if err != nil {
		return err
	}

	err = p.writeComponentConfig(station.ConfigDir)
	if err != nil {
		return err
	}

	return makeLinks(ctx, station.Links)
}

// watch calls onExit when the manager ends, unless Stop ended it.
func (p *Process) watch(manager *child, onExit func()) {
	<-manager.exited

	p.mu.Lock() // a Stop that runs holds it until the children are gone
	isRunning := slices.Contains(p.children, manager)
	p.mu.Unlock()

	if isRunning {
		onExit()
	}
}

// startBroker refuses an address that some program serves already, starts
// the broker, waits until it accepts connections and checks that the
// connection reached it, not another program that took the address.
func (p *Process) startBroker(
	ctx context.Context,
	dir string,
) (*child, error) {
	if brokerAnswers(ctx) {
		return nil, ErrBrokerInUse
	}

	program := p.Broker
	if program == "" {
		program = DefaultBroker
	}

	broker, err := startLogged(filepath.Join(dir, BrokerLog), dir, nil,
		program, "-p", brokerPort)
	if err != nil {
		return nil, err
	}

	err = awaitBroker(ctx, broker)
	if err != nil {
		broker.kill()

		return nil, err
	}

	return broker, nil
}

// prefix returns the EVerest installation.
func (p *Process) prefix() string {
	if p.Prefix == "" {
		return DefaultPrefix
	}

	return p.Prefix
}

// writeComponentConfig writes the device model that EVerest reads
// ([render.ComponentConfigDir]), when the station has a
// [render.DeviceModelFile]. A station of OCPP 1.6 has none.
func (p *Process) writeComponentConfig(dir string) error {
	// The path is the station folder plus a constant file name.
	model, err := os.ReadFile( //nolint:gosec // see above
		filepath.Join(dir, render.DeviceModelFile))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read the device model: %w", err)
	}

	files, err := render.ComponentConfig(model, os.DirFS(filepath.Join(
		p.prefix(), "share", "everest", "modules", "OCPP201",
		render.ComponentConfigDir)))
	if err != nil {
		return fmt.Errorf("make the device model: %w", err)
	}

	return replaceDir(filepath.Join(dir, render.ComponentConfigDir), files)
}

// replaceDir writes the files to target. Files of an earlier profile, with
// more EVSEs, must not stay.
func replaceDir(target string, files render.Files) error {
	err := os.RemoveAll(target)
	if err != nil {
		return fmt.Errorf("remove the old device model: %w", err)
	}

	for name, data := range files {
		file := filepath.Join(target, filepath.FromSlash(name))

		err = os.MkdirAll(filepath.Dir(file), dirMode)
		if err != nil {
			return fmt.Errorf("write the device model: %w", err)
		}

		err = os.WriteFile(file, data, fileMode)
		if err != nil {
			return fmt.Errorf("write the device model: %w", err)
		}
	}

	return nil
}

func (p *Process) startManager(station Station) (*child, error) {
	prefix := p.prefix()

	env := make([]string, noEnv, len(station.Env))
	for name, value := range station.Env {
		env = append(env, name+"="+value)
	}

	return startLogged(filepath.Join(station.ConfigDir, ManagerLog),
		station.ConfigDir, env,
		filepath.Join(prefix, "bin", "manager"),
		"--prefix", prefix,
		"--config", filepath.Join(station.ConfigDir, render.ManagerFile))
}

// startLogged starts a program in its own process group, in dir, with its
// output appended to logPath.
func startLogged(
	logPath, dir string,
	env []string,
	program string,
	args ...string,
) (*child, error) {
	// The log path is the station folder plus a constant file name.
	logFile, err := os.OpenFile(logPath, //nolint:gosec // see above
		os.O_CREATE|os.O_WRONLY|os.O_APPEND, logMode)
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}

	defer func() {
		_ = logFile.Close() // the child keeps its own copy
	}()

	// The programs are the broker and the EVerest manager; the arguments
	// come from this package.
	cmd := exec.Command(program, args...) //nolint:gosec,noctx // see above
	cmd.Dir = dir
	cmd.Stdout = logFile
	cmd.Stderr = logFile

	cmd.Env = append(os.Environ(), env...)

	attr := new(syscall.SysProcAttr)
	attr.Setpgid = true // Stop signals the manager and its modules at once
	cmd.SysProcAttr = attr

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("run %s: %w", program, err)
	}

	started := &child{cmd: cmd, exited: make(chan struct{})}

	go func() {
		_ = cmd.Wait() // the exit status of a stopped program tells nothing

		close(started.exited)
	}()

	return started, nil
}

// brokerAnswers reports whether some program accepts connections at
// [BrokerAddress].
func brokerAnswers(ctx context.Context) bool {
	var dialer net.Dialer

	conn, err := dialer.DialContext(ctx, "tcp", BrokerAddress)
	if err != nil {
		return false
	}

	_ = conn.Close() // only the answer mattered

	return true
}

// awaitBroker waits until the broker accepts connections. A broker that
// exits first could not bind the address.
func awaitBroker(ctx context.Context, broker *child) error {
	for {
		select {
		case <-broker.exited:
			return ErrBrokerInUse
		default:
		}

		if brokerAnswers(ctx) {
			return broker.alive()
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("broker not ready: %w", ctx.Err())
		case <-broker.exited:
			return ErrBrokerInUse
		case <-time.After(brokerRetry):
		}
	}
}

// alive returns ErrBrokerInUse when the child has exited.
func (c *child) alive() error {
	select {
	case <-c.exited:
		return ErrBrokerInUse
	default:
		return nil
	}
}

// terminate sends SIGTERM to the process group, and SIGKILL when ctx
// ends before the leader exits.
func (c *child) terminate(ctx context.Context) {
	_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGTERM) // gone is fine

	select {
	case <-c.exited:
	case <-ctx.Done():
	}

	c.kill() // also ends children that outlive the leader
}

// kill kills the process group at once and waits for the leader.
func (c *child) kill() {
	_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL) // gone is fine
	<-c.exited
}
