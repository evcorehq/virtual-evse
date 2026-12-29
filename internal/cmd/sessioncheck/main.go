// SPDX-License-Identifier: MIT

// Command sessioncheck checks the OCPP session in a station's OCPP
// message log folder (render.OCPPLogDir). It waits until every wanted step
// passes or the timeout ends, prints one line per step, and exits 0 when
// all passed, 1 when one did not, and 2 on a usage error.
//
//	go run ./internal/cmd/sessioncheck \
//		[-ocpp version] [-want steps] [-timeout d] <log-dir>
//
// rig/session.sh uses it; it is not part of the public API.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocppfile"
	"github.com/evcorehq/virtual-evse/internal/ocpplog"
	"github.com/evcorehq/virtual-evse/profile"
)

const (
	exitPass  = 0
	exitFail  = 1
	exitUsage = 2
	pollEvery = time.Second
	firstArg  = 1
	noWait    = time.Duration(0)
	// oneDir is the number of arguments: the log folder.
	oneDir = 1
	// dirArg is the position of the log folder among the arguments.
	dirArg = 0
)

var errUsage = errors.New(
	"usage: sessioncheck [-ocpp version] [-want steps] [-timeout d] <log-dir>")

func main() {
	os.Exit(run(os.Args[firstArg:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("sessioncheck", flag.ContinueOnError)
	flags.SetOutput(stderr)

	ocpp := flags.String("ocpp", string(profile.OCPP16),
		"OCPP version of the station: 1.6, 2.0.1 or 2.1")
	want := flags.String("want", "",
		"steps to check, comma separated (default: the whole session)")
	timeout := flags.Duration("timeout", noWait,
		"how long to wait for the steps")

	err := flags.Parse(args)
	if err != nil || flags.NArg() != oneDir {
		_, _ = fmt.Fprintln(stderr, errUsage)

		return exitUsage
	}

	dir := flags.Arg(dirArg)
	version := profile.Version(*ocpp)

	steps, err := stepsOf(version, *want)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)

		return exitUsage
	}

	results, err := await(dir, version, steps, time.Now().Add(*timeout))

	return report(stdout, stderr, results, err)
}

// stepsOf returns the steps in want, or all of them. A name that is no step of
// the version is a mistake in the command, not a fault of the station.
func stepsOf(version profile.Version, want string) ([]string, error) {
	known, err := ocpplog.Steps(version)
	if err != nil || want == "" {
		return known, err //nolint:wrapcheck // it names the version
	}

	// A full session has it only when the station reports a change.
	if version != profile.OCPP16 {
		known = append(known, ocpplog.StepUpdated)
	}

	steps := strings.Split(want, ",")
	for _, step := range steps {
		if !slices.Contains(known, step) {
			return nil, fmt.Errorf("%w\nunknown step %q, OCPP %s has %s",
				errUsage, step, version, strings.Join(known, ","))
		}
	}

	return steps, nil
}

// await checks the steps until all pass or the deadline is over.
func await(
	dir string,
	version profile.Version,
	steps []string,
	deadline time.Time,
) ([]ocpplog.Result, error) {
	for {
		results, err := check(dir, version, steps)
		passed := err == nil && !slices.ContainsFunc(results,
			func(r ocpplog.Result) bool { return !r.Passed })

		if passed || !time.Now().Before(deadline) {
			return results, err
		}

		time.Sleep(pollEvery)
	}
}

// report prints the results, also when there is an error too.
func report(stdout, stderr io.Writer, results []ocpplog.Result, err error) int {
	code := exitPass

	if err != nil {
		_, _ = fmt.Fprintln(stderr, "sessioncheck:", err)
		code = exitFail
	}

	for _, result := range results {
		_, _ = fmt.Fprintln(stdout, result)

		if !result.Passed {
			code = exitFail
		}
	}

	return code
}

// check parses every log file in dir, in name order (EVerest names them
// by time stamp), and checks the steps. The results come with the error of a
// log that has a wrong part.
func check(
	dir string,
	version profile.Version,
	steps []string,
) ([]ocpplog.Result, error) {
	var frames []ocpplog.Frame

	names := slices.Sorted(maps.Keys(ocppfile.List(dir)))
	wrong := make([]error, len(names))

	for index, name := range names {
		more, err := parseFile(name, version)

		frames = append(frames, more...)
		wrong[index] = err
	}

	results, err := ocpplog.Check(frames, version, steps)
	if err != nil {
		return nil, fmt.Errorf("check the session: %w", err)
	}

	return results, errors.Join(wrong...)
}

func parseFile(
	name string,
	version profile.Version,
) ([]ocpplog.Frame, error) {
	file, err := os.Open(name) //nolint:gosec // a path the caller names
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}

	defer func() { _ = file.Close() }()

	frames, err := ocpplog.Parse(file, version)
	if err != nil {
		return frames, fmt.Errorf("%s: %w", name, err)
	}

	return frames, nil
}
