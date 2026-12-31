//go:build unix

// SPDX-License-Identifier: MIT

package backend

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
)

// envProxy is the variable from which the WebSocket client of EVerest takes
// its proxy.
const envProxy = "http_proxy"

// ErrProxyName is the error [Process.Start] wraps when this host cannot look
// up the proxy in [Station] Env, the relay of a station. That needs a system
// that resolves every name below .localhost.
var ErrProxyName = errors.New("this host does not resolve the name of the " +
	"relay; install libnss-myhostname")

// checkProxy checks that EVerest can look up its proxy. EVerest only logs
// that it cannot, and then never connects. It uses the resolver of the C
// library, so ask that one.
func checkProxy(ctx context.Context, env map[string]string) error {
	name, hasProxy := env[envProxy]
	if !hasProxy {
		return nil
	}

	//nolint:gosec // the name comes from this module
	err := exec.CommandContext(ctx, "getent", "ahosts", name).Run()
	if err != nil {
		return fmt.Errorf("%w: %s: %w", ErrProxyName, name, err)
	}

	return nil
}
