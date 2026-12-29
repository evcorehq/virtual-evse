#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Checks the protos under proto/:
#
#   1. buf lint passes.
#   2. The Go code is what buf generate writes: it changes nothing.
#   3. buf breaking finds no breaking change against a base git ref, given as
#      the first argument. With no argument, or a base that has no protos
#      yet, this check is skipped.
#
# buf, protoc-gen-go and protoc-gen-go-grpc must be on PATH. make proto-check
# installs them at the pinned versions and runs this script.
set -euo pipefail

base="${1:-}"

if [[ -z "$(find proto -name '*.proto' -print -quit 2>/dev/null)" ]]; then
  echo "No .proto files under proto/: nothing to check."
  exit 0
fi

buf lint

# state prints the changes of the working tree, which can have some before. git
# diff leaves out new files, so the generated ones get a hash.
state() {
  git status --porcelain
  git --no-pager diff
  git ls-files --others --exclude-standard -z '*.pb.go' |
    xargs -0 git hash-object --
}

before="$(state)"
buf generate
if [[ "$(state)" != "${before}" ]]; then
  echo "::error::The generated code is not up to date. Run make proto and commit the result."
  state
  exit 1
fi
echo "The generated code is up to date."

if [[ -z "${base}" ]]; then
  echo "No base ref: skipping buf breaking."
  exit 0
fi

if ! git ls-tree -r --name-only "${base}" -- proto | grep -q '\.proto$'; then
  echo "The base ${base} has no .proto files: skipping buf breaking."
  exit 0
fi

buf breaking --against ".git#ref=${base}"
echo "No breaking change against ${base}."
