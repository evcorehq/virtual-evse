#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
set -euo pipefail

# Writes the shell completions of vevse, for the packages of a release.

if [[ $# -ne 1 ]]; then
  echo "usage: $0 <folder>" >&2
  exit 2
fi

mkdir -p "$1"
go run ./cmd/vevse completion bash >"$1/vevse.bash"
go run ./cmd/vevse completion zsh >"$1/_vevse"
go run ./cmd/vevse completion fish >"$1/vevse.fish"
