// SPDX-License-Identifier: MIT

package container

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"hash/crc32"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Labels of every container this package starts.
const (
	// LabelDataDir holds the data folder of the server that owns the
	// container.
	LabelDataDir = "dev.evcore.vevse.data-dir"
	// LabelStation holds the station identity.
	LabelStation = "dev.evcore.vevse.station"
)

// ErrDocker is the error that a failed docker command wraps.
var ErrDocker = errors.New("docker")

const (
	docker     = "docker"
	flagLabel  = "--label"
	remove     = "rm"
	flagFilter = "--filter"
	// filterLabel starts the value of flagFilter.
	filterLabel = "label="
	flagForce   = "--force"
	namePrefix  = "vevse-"
	// changedPrefix starts the name of a container that does not have the
	// exact identity in it.
	changedPrefix = "vevse."
	// hostGateway makes [HostName] work on Linux as on Docker Desktop.
	hostGateway = HostName + ":host-gateway"
	apiPort     = "50051"
	publish     = "127.0.0.1::" + apiPort
	// stationsDir is the --data-dir of the vevse serve in the image.
	stationsDir = "/var/lib/vevse/"
	// cleanUp bounds the removal of a container, also when the context of
	// the caller has ended.
	cleanUp = 30 * time.Second
	// lastOutput is how long Exec waits for the output of a command that has
	// ended.
	lastOutput = time.Second
)

// Runner runs a command and returns what it prints.
type Runner func(
	ctx context.Context,
	name string,
	args ...string,
) (string, error)

// Exec is the [Runner] that runs the command on this host.
func Exec(ctx context.Context, name string, args ...string) (string, error) {
	// The command is always "docker"; its arguments come from this package.
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // see above
	// docker can be a script. A child of it that goes on does not hold up
	// Exec.
	cmd.WaitDelay = lastOutput

	out, err := cmd.Output()
	if err == nil {
		return strings.TrimSpace(string(out)), nil
	}

	if ctx.Err() != nil { // that can be why docker was killed
		err = fmt.Errorf("%w: %w", ctx.Err(), err)
	}

	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		stderr := string(bytes.TrimSpace(exitErr.Stderr))
		if stderr != "" {
			return "", fmt.Errorf("%w: %w: %s", ErrDocker, err, stderr)
		}
	}

	return "", fmt.Errorf("%w: %w", ErrDocker, err)
}

// Sweep removes the containers that a server with the same data folder left
// behind, for example after a crash. Call it before the first Start, and
// never while another server uses the folder.
func Sweep(ctx context.Context, run Runner, dataDir string) error {
	_, err := removeLabelled(ctx, run,
		flagFilter, filterLabel+ownerLabel(dataDir))
	if err != nil || dataDir == labelOf(dataDir) {
		return err
	}

	// Up to v0.3.0 the label had the path as it was written.
	_, err = removeLabelled(ctx, run,
		flagFilter, filterLabel+label(LabelDataDir, dataDir))

	return err
}

// removeLabelled removes the containers that "docker ps" finds with the
// filters, and returns how many there were.
func removeLabelled(
	ctx context.Context, run Runner, filters ...string,
) (int, error) {
	out, err := run(ctx, docker,
		append([]string{"ps", "--all", "--quiet"}, filters...)...)
	if err != nil {
		return noneLeft, fmt.Errorf("container: list old containers: %w", err)
	}

	left := strings.Fields(out)
	if len(left) == noneLeft {
		return noneLeft, nil
	}

	_, err = run(ctx, docker,
		append([]string{remove, flagForce}, left...)...)
	if err != nil {
		return noneLeft, fmt.Errorf("container: remove old containers: %w",
			err)
	}

	return len(left), nil
}

// removeOne removes a container, also when ctx has ended.
func removeOne(ctx context.Context, run Runner, name string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUp)
	defer cancel()

	_, err := run(ctx, docker, remove, flagForce, name)

	return err
}

// runArgs returns the "docker run" arguments for a station.
func runArgs(cfg Config) []string {
	stationID := cfg.Profile.StationID
	args := []string{
		"run", "--detach",
		"--name", containerName(stationID),
		flagLabel, ownerLabel(cfg.DataDir),
		flagLabel, label(LabelStation, stationID),
		"--publish", publish,
		"--add-host", hostGateway,
		"--mount", mountSpec(cfg.dir(), stationsDir+stationID),
	}

	if cfg.Profile.IsDC() {
		// The link between car and charger (backend.Station).
		args = append(args, "--cap-add", "NET_ADMIN")
	}

	if cfg.User != "" {
		args = append(args, "--user", cfg.User)
	}

	return append(args, cfg.Image)
}

// label returns the label as the docker CLI takes it.
func label(name, value string) string {
	return name + "=" + value
}

// ownerLabel returns the label of the server with the data folder, however the
// path is written.
func ownerLabel(dataDir string) string {
	return label(LabelDataDir, labelOf(dataDir))
}

// labelOf returns the one form of a data folder that labels have. It has
// slashes on every system.
func labelOf(dataDir string) string {
	return filepath.ToSlash(filepath.Clean(dataDir))
}

// containerName turns a station identity into a container name. Docker
// allows a-z, A-Z, 0-9 and _.- in a name; an identity may also hold *=+|@
// (OCPP-J section 3.1.1), which become a dash. Such a name has a checksum at
// the end, which keeps cp+1 and cp=1 apart, and a dot after vevse, which no
// name of another identity has there.
func containerName(stationID string) string {
	name := strings.Map(func(char rune) rune {
		if strings.ContainsRune("*=+|@", char) {
			return '-'
		}

		return char
	}, stationID)

	if name == stationID {
		return namePrefix + name
	}

	return fmt.Sprintf("%s%s-%08x", changedPrefix, name,
		crc32.ChecksumIEEE([]byte(stationID)))
}

// mountSpec returns the writable bind mount of source at target. The
// --mount value is one CSV record, so a folder that holds a comma or a
// quote is quoted.
func mountSpec(source, target string) string {
	var record strings.Builder

	writer := csv.NewWriter(&record)
	_ = writer.Write([]string{ // a strings.Builder never fails a write
		"type=bind", "source=" + source, "target=" + target,
	})
	writer.Flush()

	return strings.TrimSuffix(record.String(), "\n")
}
