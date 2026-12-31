// SPDX-License-Identifier: MIT

package backend

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

const (
	// capNetAdmin is CAP_NET_ADMIN, the right to change the network.
	capNetAdmin = 12
	// peerSuffix makes the name of the far end of a link.
	peerSuffix = "x"

	linkWait  = 5 * time.Second
	linkRetry = 100 * time.Millisecond
)

// makeLinks makes a pair of network interfaces for each name, and waits until
// it has a link-local IPv6 address. The pair ends in this network, so what a
// charger and its car send there reaches nobody else.
func makeLinks(ctx context.Context, names []string) error {
	for _, name := range names {
		err := makeLink(ctx, name)
		if err != nil {
			return err
		}
	}

	return nil
}

func makeLink(ctx context.Context, name string) error {
	peer := name + peerSuffix

	// The pair of the start before can be there, and not be ready.
	_, err := net.InterfaceByName(name)
	if err != nil {
		err = changeNetwork(ctx, "add", name, "type", "veth",
			"peer", "name", peer)
		if err != nil {
			return err
		}
	}

	for _, end := range []string{peer, name} {
		err = changeNetwork(ctx, "set", end, "up")
		if err != nil {
			return err
		}
	}

	return awaitAddress(ctx, name)
}

// changeNetwork runs ip link. It passes the right to change the network on,
// which a program that is not of root loses otherwise.
func changeNetwork(ctx context.Context, args ...string) error {
	// The arguments come from this package.
	cmd := exec.CommandContext(ctx, "ip", //nolint:gosec // see above
		append([]string{"link"}, args...)...)
	cmd.SysProcAttr = new(syscall.SysProcAttr)
	cmd.SysProcAttr.AmbientCaps = []uintptr{capNetAdmin}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: ip link %s, which needs CAP_NET_ADMIN: %w: %s",
			ErrNoLink, strings.Join(args, " "), err, bytes.TrimSpace(out))
	}

	return nil
}

// awaitAddress waits for the link-local address, which the kernel gives.
func awaitAddress(ctx context.Context, name string) error {
	ctx, cancel := context.WithTimeout(ctx, linkWait)
	defer cancel()

	for {
		if hasLinkLocal(name) {
			return nil
		}

		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %s has no IPv6 address", ErrNoLink, name)
		case <-time.After(linkRetry):
		}
	}
}

func hasLinkLocal(name string) bool {
	link, err := net.InterfaceByName(name)
	if err != nil {
		return false
	}

	addresses, err := link.Addrs()
	if err != nil {
		return false
	}

	for _, address := range addresses {
		network, ok := address.(*net.IPNet)
		if ok && network.IP.To4() == nil &&
			network.IP.IsLinkLocalUnicast() {
			return true
		}
	}

	return false
}
