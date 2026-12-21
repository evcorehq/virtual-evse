// SPDX-License-Identifier: MIT

// Command sessioncheck checks the OCPP 1.6 session in a station's OCPP
// message log folder (render.OCPPLogDir). It waits until every wanted step
// passes or the timeout ends, prints one line per step, and exits 0 when
// all passed, 1 when one did not, and 2 on a usage error.
//
//	go run ./internal/cmd/sessioncheck [-want steps] [-timeout d] <log-dir>
//
// rig/session.sh uses it; it is not part of the public API.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/evcorehq/virtual-evse/internal/ocpplog"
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
	"usage: sessioncheck [-want steps] [-timeout d] <log-dir>")

func main() {
	os.Exit(run(os.Args[firstArg:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("sessioncheck", flag.ContinueOnError)
	flags.SetOutput(stderr)

	want := flags.String("want", strings.Join(ocpplog.Steps16(), ","),
		"steps to check, comma separated")
	timeout := flags.Duration("timeout", noWait,
		"how long to wait for the steps")

	err := flags.Parse(args)
	if err != nil || flags.NArg() != oneDir {
		_, _ = fmt.Fprintln(stderr, errUsage)

		return exitUsage
	}

	dir := flags.Arg(dirArg)
	steps := strings.Split(*want, ",")
	deadline := time.Now().Add(*timeout)

	for {
		results, err := check(dir, steps)
		passed := err == nil && !slices.ContainsFunc(results,
			func(r ocpplog.Result) bool { return !r.Passed })

		if passed || !time.Now().Before(deadline) {
			return report(stdout, stderr, results, err)
		}

		time.Sleep(pollEvery)
	}
}

func report(stdout, stderr io.Writer, results []ocpplog.Result, err error) int {
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "sessioncheck:", err)

		return exitFail
	}

	code := exitPass

	for _, result := range results {
		_, _ = fmt.Fprintln(stdout, result)

		if !result.Passed {
			code = exitFail
		}
	}

	return code
}

// check parses every log file in dir, in name order (EVerest names them
// by time stamp), and checks the steps.
func check(dir string, steps []string) ([]ocpplog.Result, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.log"))
	if err != nil {
		return nil, fmt.Errorf("list logs: %w", err)
	}

	var frames []ocpplog.Frame

	for _, name := range files {
		if strings.HasSuffix(name, ".security.log") {
			continue
		}

		more, err := parseFile(name)
		if err != nil {
			return nil, err
		}

		frames = append(frames, more...)
	}

	return ocpplog.Check(frames, steps), nil
}

func parseFile(name string) ([]ocpplog.Frame, error) {
	file, err := os.Open(name) //nolint:gosec // a path the caller names
	if err != nil {
		return nil, fmt.Errorf("open log: %w", err)
	}

	defer func() { _ = file.Close() }()

	frames, err := ocpplog.Parse(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}

	return frames, nil
}
