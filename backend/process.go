//go:build unix

// SPDX-License-Identifier: MIT

package backend

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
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

// ErrStationExists is the error [Process.Start] wraps when a station of
// that name runs already.
var ErrStationExists = errors.New("station runs already")

// ErrNoStation is the error [Process.Stop] wraps for an unknown name.
var ErrNoStation = errors.New("no such station")

const (
	wrapStart   = "start station %s: %w"
	noEnv       = 0
	brokerPort  = "1883"
	logMode     = 0o600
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

	mu      sync.Mutex
	running map[string][]*exec.Cmd
}

var _ Runtime = (*Process)(nil)

// Start starts the broker, waits until it accepts connections, then
// starts the manager with ConfigDir/config.yaml. Image and Env are
// ignored, except that Env is added to the manager's environment.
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

	if _, ok := p.running[station.Name]; ok {
		return fmt.Errorf(wrapStart, station.Name, ErrStationExists)
	}

	broker, err := p.startBroker(ctx, station.ConfigDir)
	if err != nil {
		return fmt.Errorf(wrapStart, station.Name, err)
	}

	manager, err := p.startManager(station)
	if err != nil {
		stopGroup(broker)

		return fmt.Errorf(wrapStart, station.Name, err)
	}

	if p.running == nil {
		p.running = map[string][]*exec.Cmd{}
	}

	p.running[station.Name] = []*exec.Cmd{manager, broker}

	return nil
}

// Stop ends the manager and its modules, then the broker. It sends
// SIGTERM to each process group and SIGKILL when ctx ends first.
func (p *Process) Stop(ctx context.Context, name string) error {
	p.mu.Lock()
	cmds, ok := p.running[name]
	delete(p.running, name)
	p.mu.Unlock()

	if !ok {
		return fmt.Errorf("stop station %s: %w", name, ErrNoStation)
	}

	for _, cmd := range cmds {
		terminate(ctx, cmd)
	}

	return nil
}

func (p *Process) startBroker(
	ctx context.Context,
	dir string,
) (*exec.Cmd, error) {
	program := p.Broker
	if program == "" {
		program = DefaultBroker
	}

	cmd, err := startLogged(filepath.Join(dir, BrokerLog), dir, nil,
		program, "-p", brokerPort)
	if err != nil {
		return nil, err
	}

	err = awaitBroker(ctx)
	if err != nil {
		stopGroup(cmd)

		return nil, err
	}

	return cmd, nil
}

func (p *Process) startManager(station Station) (*exec.Cmd, error) {
	prefix := p.Prefix
	if prefix == "" {
		prefix = DefaultPrefix
	}

	env := make([]string, noEnv, len(station.Env))
	for name, value := range station.Env {
		env = append(env, name+"="+value)
	}

	return startLogged(filepath.Join(station.ConfigDir, ManagerLog),
		station.ConfigDir, env,
		filepath.Join(prefix, "bin", "manager"),
		"--prefix", prefix,
		"--config", filepath.Join(station.ConfigDir, "config.yaml"))
}

// startLogged starts a program in its own process group, in dir, with its
// output appended to logPath.
func startLogged(
	logPath, dir string,
	env []string,
	program string,
	args ...string,
) (*exec.Cmd, error) {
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

	return cmd, nil
}

func awaitBroker(ctx context.Context) error {
	var dialer net.Dialer

	for {
		conn, err := dialer.DialContext(ctx, "tcp", BrokerAddress)
		if err == nil {
			_ = conn.Close() // the broker accepted; that is all we need

			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("broker not ready: %w", err)
		case <-time.After(brokerRetry):
		}
	}
}

// terminate sends SIGTERM to the process group, and SIGKILL when ctx
// ends before the leader exits.
func terminate(ctx context.Context, cmd *exec.Cmd) {
	exited := make(chan struct{})

	go func() {
		_ = cmd.Wait() // the exit status of a stopped station tells nothing

		close(exited)
	}()

	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) // gone already is fine

	select {
	case <-exited:
	case <-ctx.Done():
	}

	kill(cmd) // also ends children that outlive the leader
	<-exited
}

// stopGroup kills the process group at once and waits for the leader.
func stopGroup(cmd *exec.Cmd) {
	kill(cmd)
	_ = cmd.Wait() // the exit status of a killed process tells nothing
}

func kill(cmd *exec.Cmd) {
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) // gone already is fine
}
