// SPDX-License-Identifier: MIT

// Command vevse runs virtual charging stations and drives them (ADR 0013).
//
// "vevse serve" owns the stations and serves the gRPC API of
// proto/vevse/v1/station.proto. Every other command is a client of it: it
// finds the server with --server or VEVSE_SERVER (default
// 127.0.0.1:50051), so the CLI and the server can each run natively or in
// a container.
//
//	vevse serve
//	vevse station start --profile cp001.json
//	vevse evse plug-in --station cp001 --evse 1
//	vevse token present --station cp001 --evse 1 --id AABBCCDD
//	vevse events --station cp001
//	vevse evse unplug --station cp001 --evse 1
//	vevse station stop --station cp001
//
// Output is plain text, or JSON with --output json. Exit codes:
//
//	0  success
//	1  the server refused the request, or the command failed
//	2  wrong command line
//	3  the server cannot be reached, or speaks another API version
package main

import (
	"os"
)

// firstArg is the index of the first argument after the program name.
const firstArg = 1

func main() {
	os.Exit(run(os.Args[firstArg:], os.Stdout, os.Stderr))
}
