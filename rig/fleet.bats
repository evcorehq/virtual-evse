#!/usr/bin/env bats
# SPDX-License-Identifier: MIT
#
# Tests of fleet.sh with stand-ins for go, vevse, docker and curl. The
# Session workflow runs it with real stations.

setup() {
  SCRIPT="${BATS_TEST_DIRNAME}/fleet.sh"
  OUT="${BATS_TEST_TMPDIR}/out"
  BIN="${BATS_TEST_TMPDIR}/bin"
  export CALLS="${BATS_TEST_TMPDIR}/calls.txt"
  export CGROUPS="${BATS_TEST_TMPDIR}/cgroup" INTERVAL=0.1
  mkdir -p "${BIN}" "${CGROUPS}/docker/abc"
  echo 104857600 >"${CGROUPS}/docker/abc/memory.current"
  echo "inactive_file 0" >"${CGROUPS}/docker/abc/memory.stat"
  echo "usage_usec 7000000" >"${CGROUPS}/docker/abc/cpu.stat"

  stand_in vevse <<'SH'
case "$*" in
*"fleet list"*)
  echo '[{"station_id":"cp001","card":"EC1","ocpp_version":"1.6"},
    {"station_id":"cp002","card":"EC2","ocpp_version":"2.0.1"}]' ;;
*"fleet run"*)
  echo "$*" >>"$CALLS"
  sleep 0.5
  [ -n "${FAILS:-}" ] || exit 0
  echo "STATION  LAST ERROR"
  echo "cp002  no answer to the end of the transaction"
  # More than a pipe holds, for a reader that stops early.
  awk -v count="${MORE:-0}" 'BEGIN {
    for (i = 1; i <= count; i++) printf "more%d  %200s\n", i, "no answer"
  }'
  logs="${0%/*}/data/1/cp002/ocpp-logs"
  mkdir -p "$logs"
  printf 't1: a>b Heartbeat\n[]\n\nt2: a>b TransactionEvent\n[2]\n' \
    >"$logs/cp002.log"
  printf 'Closed websocket\nPowerMeter\n' >"${logs%/*}/everest.log"
  exit 1 ;;
serve*) exec sleep 60 ;;
esac
SH
  # go build -o <program> ./cmd/vevse
  stand_in go <<<'cp "${0%/*}/vevse" "$3"'
  # The last call looks for containers that are left.
  stand_in docker <<'SH'
case "$*" in
*--quiet*) echo "${LEFT:-}" ;;
*) echo "abc cp001" ;;
esac
SH
  stand_in curl <<'SH'
while [ $# -gt 1 ]; do
  [ "$1" != --data ] || body="$2"
  shift
done
echo "$1 $body" >>"$CALLS"
case "$body" in
*"${REFUSES:-no such text}"*) CODE=400 ;;
esac
printf '%s' "${CODE:-204}"
SH
  PATH="${BIN}:${PATH}"
}

# stand_in writes a program with the script on its standard input.
stand_in() {
  { echo '#!/usr/bin/env bash' && cat; } >"${BIN}/$1"
  chmod +x "${BIN}/$1"
}

@test "the config file has the settings" {
  OCPP=2.1 STATIONS=7 SESSIONS=4 CSMS_URL=ws://csms/ run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 0 ]
  grep -qx 'ocpp: "2.1"' "${OUT}/fleet.yml"
  grep -qx 'count: 7' "${OUT}/fleet.yml"
  grep -qx 'sessions: 4' "${OUT}/fleet.yml"
  grep -qx '  csmsUrl: "ws://csms/"' "${OUT}/fleet.yml"
}

@test "each station and card is registered as its version needs" {
  run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 0 ]
  local url=http://127.0.0.1:8100/v1
  grep -qxF "${url}/stations/cp001 {\"ocppVersion\":\"1.6\"}" "${CALLS}"
  grep -qxF "${url}/id-tokens/EC1 {\"status\":\"Accepted\",\"ocppVersion\":\"1.6\"}" "${CALLS}"
  grep -qxF "${url}/stations/cp002 {\"ocppVersion\":\"2.0.1\"}" "${CALLS}"
  local card='{"status":"Accepted","ocppVersion":"2.0.1","type":"ISO14443"}'
  grep -qxF "${url}/id-tokens/EC2 ${card}" "${CALLS}"
}

@test "with a root certificate the CSMS signs the certificates" {
  local root="${BATS_TEST_TMPDIR}/ca.pem"
  touch "${root}"
  ENROL_ROOT_CA="${root}" ENROL_CSMS_URL=wss://csms:8443/ ORGANIZATION=owner \
    run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 0 ]
  grep -qx '  securityProfile: 3' "${OUT}/fleet.yml"
  grep -qx '  organizationName: "owner"' "${OUT}/fleet.yml"
  grep -qx "csms-root-ca: \"${root}\"" "${OUT}/fleet.yml"
  grep -qx 'enrol: "http://127.0.0.1:8100"' "${OUT}/fleet.yml"
  grep -qx 'enrol-csms-url: "wss://csms:8443/"' "${OUT}/fleet.yml"
  grep -q '/id-tokens/EC1 ' "${CALLS}"
  run grep -q '/stations/' "${CALLS}"
  [ "${status}" -eq 1 ]
}

@test "an older adapter gets a card without the OCPP version" {
  REFUSES='"Accepted","ocppVersion"' run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 0 ]
  local url=http://127.0.0.1:8100/v1
  grep -qxF "${url}/id-tokens/EC1 {\"status\":\"Accepted\"}" "${CALLS}"
  local card='{"status":"Accepted","type":"ISO14443"}'
  grep -qxF "${url}/id-tokens/EC2 ${card}" "${CALLS}"
}

@test "a card that the target does not take stops the run" {
  CODE=501 run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 1 ]
  [[ "${output}" == *"PUT /v1/id-tokens/EC1: HTTP 501"* ]]
  [[ "${output}" != *"PUT /v1/stations"* ]]
}

@test "random events go in a file, one per line" {
  RANDOM_EVENTS="40% reboot;10% car-pause" run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 0 ]
  [ "$(cat "${OUT}/random.txt")" = $'40% reboot\n10% car-pause' ]
  grep -q -- "--random ${OUT}/random.txt" "${CALLS}"
}

@test "the cars and the seed go to the fleet" {
  CARS=rig/cars.yml SEED=493 run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 0 ]
  grep -q -- "--seed 493 --cars rig/cars.yml" "${CALLS}"
}

@test "a failed station shows its messages and its connection" {
  FAILS=1 run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 1 ]
  [[ "${output}" == *"messages of cp002"* ]]
  [[ "${output}" == *"t2: a>b TransactionEvent [2]"* ]]
  [[ "${output}" != *Heartbeat* ]]
  [[ "${output}" == *"connection of cp002"*"Closed websocket"* ]]
  [[ "${output}" != *PowerMeter* ]]
}

@test "many failed stations show the messages of the first four" {
  FAILS=1 MORE=1000 run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 1 ]
  [ "$(grep -c "messages of" <<<"${output}")" -eq 4 ]
  [[ "${output}" == *"messages of cp002"*"messages of more3"* ]]
  # The script goes on to the usage of the machine.
  [ -s "${OUT}/usage.tsv" ]
  tail -n 1 "${OUT}/summary.txt" | grep -v "no answer"
}

@test "a container that is left fails the run" {
  LEFT=abc run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 1 ]
  [[ "${output}" == *"containers left: abc"* ]]
}

@test "a run without usage samples still looks for containers" {
  export CGROUPS="${BATS_TEST_TMPDIR}/none"
  LEFT=abc run bash "${SCRIPT}" "${OUT}"
  [ "${status}" -eq 1 ]
  [[ "${output}" == *"containers left: abc"* ]]
}
