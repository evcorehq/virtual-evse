// SPDX-License-Identifier: MIT

package main

import (
	"regexp"
	"runtime/debug"
)

const (
	imageName = "ghcr.io/evcorehq/virtual-evse"
	// imageOfMain is the tag that CI builds from the main branch.
	imageOfMain = "main"
	// unknownVersion is the version of a build without build information.
	unknownVersion = "unknown"
)

// version returns the version of this program as Go knows it: v0.2.0 for a
// release, or a longer one with the commit for any other build.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return unknownVersion
	}

	return info.Main.Version
}

// imageOf returns the image for a version of this program: that of the same
// release, so a later change on main does not reach it, or that of main.
func imageOf(version string) string {
	release := regexp.MustCompile(`^v(\d+\.\d+\.\d+)$`)
	if release.MatchString(version) {
		return release.ReplaceAllString(version, imageName+":$1")
	}

	return imageName + ":" + imageOfMain
}
