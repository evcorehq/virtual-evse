#!/usr/bin/env bats
# SPDX-License-Identifier: MIT
#
# Tests of usage.sh, which measures what the stations of a fleet need.

setup() {
  SCRIPT="${BATS_TEST_DIRNAME}/usage.sh"
  SAMPLES="${BATS_TEST_TMPDIR}/usage.tsv"
  MB=1048576
}

# sample adds a line: seconds, version, stations, MB, CPU seconds, free MB.
sample() {
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$(($4 * MB))" \
    "$(($5 * 1000000))" "$(($6 * MB))" >>"${SAMPLES}"
}

@test "report averages the samples in which every station runs" {
  sample 0 start 0 0 0 1000
  sample 5 2.1 1 500 9 900 # one of two stations: left out
  sample 10 2.1 2 180 10 820
  sample 20 2.1 2 200 11 800
  sample 25 2.1 1 100 11 900
  run bash "${SCRIPT}" report "${SAMPLES}"
  [ "${status}" -eq 0 ]
  # 200 MB / 2 stations, and 1 s of CPU in 10 s for 2 stations.
  [[ "${lines[1]}" =~ ^OCPP\ 2\.1\ +2\ +100\ MB\ +5\.0\ %$ ]]
  # The machine went from 1000 to 800 MB.
  [[ "${lines[2]}" =~ ^Machine,\ per\ station\ +2\ +100\ MB ]]
}

@test "report has a line per version, in order" {
  sample 0 start 0 0 0 1000
  sample 10 2.1 1 90 1 800
  sample 10 1.6 1 80 1 800
  run bash "${SCRIPT}" report "${SAMPLES}"
  [ "${status}" -eq 0 ]
  [[ "${lines[1]}" == "OCPP 1.6 "* ]]
  [[ "${lines[2]}" == "OCPP 2.1 "* ]]
}

@test "report fails without a sample of a station" {
  sample 0 start 0 0 0 1000
  run bash "${SCRIPT}" report "${SAMPLES}"
  [ "${status}" -eq 1 ]
  [[ "${output}" == *"no samples of a station"* ]]
}

@test "watch reads the control group of each container" {
  local groups="${BATS_TEST_TMPDIR}/cgroup" bin="${BATS_TEST_TMPDIR}/bin"
  mkdir -p "${groups}/docker/abc" "${bin}"
  echo $((100 * MB)) >"${groups}/docker/abc/memory.current"
  echo "inactive_file $((10 * MB))" >"${groups}/docker/abc/memory.stat"
  echo "usage_usec 7000000" >"${groups}/docker/abc/cpu.stat"
  printf '#!/bin/sh\necho "def "\necho "abc cp001"\n' >"${bin}/docker"
  chmod +x "${bin}/docker"
  printf 'cp001\tEC000001\t2.0.1\n' >"${BATS_TEST_TMPDIR}/list.txt"

  PATH="${bin}:${PATH}" CGROUPS="${groups}" INTERVAL=0.2 \
    run timeout 2 bash "${SCRIPT}" watch /data "${BATS_TEST_TMPDIR}/list.txt"
  [[ "${lines[0]}" == *$'\tstart\t0\t0\t0\t'* ]]
  [[ "${lines[1]}" == *$'\t2.0.1\t1\t'"$((90 * MB))"$'\t7000000\t'* ]]
}

@test "a wrong command prints the usage" {
  run bash "${SCRIPT}" measure
  [ "${status}" -eq 2 ]
  [[ "${output}" == usage:* ]]
}
