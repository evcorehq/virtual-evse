#!/usr/bin/env bash
# Checks the protos under proto/:
#
#   1. buf lint passes.
#   2. The committed Go code is what buf generate writes.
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

buf generate
changes="$(git status --porcelain)"
if [[ -n "${changes}" ]]; then
  echo "::error::The generated code is not up to date. Run make proto and commit the result."
  echo "${changes}"
  git --no-pager diff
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
