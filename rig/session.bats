#!/usr/bin/env bats
# SPDX-License-Identifier: MIT
#
# Tests of session.sh with stand-ins for go, vevse, docker and curl. The
# Session workflow runs it with a real station.

setup() {
  SCRIPT="${BATS_TEST_DIRNAME}/session.sh"
  OUT="${BATS_TEST_TMPDIR}/out"
  RIG="${BATS_TEST_TMPDIR}/conformance"
  BIN="${BATS_TEST_TMPDIR}/bin"
  export CALLS="${BATS_TEST_TMPDIR}/calls.txt"
  export FOLDER="${BATS_TEST_TMPDIR}/folder.txt"
  export VEVSE_IMAGE=native
  mkdir -p "${BIN}" "${RIG}/rig"

  # The server keeps the name of its data folder for the station.
  stand_in vevse <<'SH'
shift 2 # --server <address>, or serve --grpc
case "$*" in
version) [ -s "$FOLDER" ] ;; # the server is up
*--data-dir*)
  echo "$3" >"$FOLDER"
  trap 'exit "${ENDS:-0}"' TERM
  while :; do /bin/sleep 0.1; done ;;
"station start"*)
  /bin/sleep 0.3 # an early reader of the events comes first
  echo start >>"$CALLS"
  [ -z "${DOWN:-}" ] || exit 0
  logs="$(cat "$FOLDER")/VEVSE16/ocpp-logs"
  mkdir -p "$logs" && touch "$logs/boot.log" ;;
events*) echo events >>"$CALLS" ;;
"fault raise"*)
  case "$3" in
  "${QUIET:-}") code= ;;
  emergency-stop) code=CX008 ;;
  lock-stuck) code=CX001 ;;
  lock-forced) code=ConnectorLockUnexpectedOpen ;;
  esac
  echo "$code" >>"$(cat "$FOLDER")/VEVSE16/ocpp-logs/boot.log" ;;
esac
SH
  # go build -o <program> <package>, or go run <sessioncheck> ... <logs>
  stand_in go <<'SH'
if [ "$1" = build ]; then
  rm -f "$FOLDER" # of the run before
  cp "${0%/*}/vevse" "$3"
  exit
fi
ls "${@: -1}"/*.log >/dev/null 2>&1 || { echo "FAIL $*"; exit 1; }
echo "pass $*"
SH
  stand_in docker <<<'echo "docker $*" >>"$CALLS"'
  stand_in curl <<<"printf 204"
  stand_in sleep <<<"exec /bin/sleep 0.1"
  stand_in mosquitto <<<true
  cp "${BIN}/mosquitto" "${RIG}/rig/make-certificates.sh"
  PATH="${BIN}:${PATH}"
}

# stand_in writes a program with the script on its standard input.
stand_in() {
  { echo '#!/usr/bin/env bash' && cat; } >"${BIN}/$1"
  chmod +x "${BIN}/$1"
}

@test "a session with every answer succeeds" {
  CSMS_URL=ws://csms/ run bash "${SCRIPT}" none "${RIG}" "${OUT}"
  [ "${status}" -eq 0 ]
  grep -q '^pass.*BootNotification,Authorize' "${OUT}/result.txt"
}

@test "a second run does not pass on the logs of the first" {
  export CSMS_URL=ws://csms/
  bash "${SCRIPT}" none "${RIG}" "${OUT}"
  DOWN=1 run bash "${SCRIPT}" none "${RIG}" "${OUT}"
  [ "${status}" -eq 1 ]
  [ ! -e "${OUT}/result.txt" ]
  [[ "$(cat "${OUT}/steps.txt")" != *pass* ]]
}

@test "a fault that the CSMS does not get fails the run" {
  export CSMS_URL=ws://csms/
  while read -r name code; do
    QUIET="${name}" run bash "${SCRIPT}" none "${RIG}" "${OUT}"
    [ "${status}" -eq 1 ]
    [[ "${output}" == *"does not report ${code}"* ]]
  done <<'FAULTS'
emergency-stop CX008
lock-stuck CX001
lock-forced ConnectorLockUnexpectedOpen
FAULTS
}

@test "the events are read from a station that is there" {
  CSMS_URL=ws://csms/ run bash "${SCRIPT}" none "${RIG}" "${OUT}"
  [ "${status}" -eq 0 ]
  [ "$(cat "${CALLS}")" = $'start\nevents' ]
}

@test "the target stops also when the server ends with an error" {
  ENDS=1 run bash "${SCRIPT}" engine "${RIG}" "${OUT}"
  [ "${status}" -eq 0 ]
  [[ "${output}" == *"vevse serve ended with an error"* ]]
  [[ "$(tail -n 1 "${CALLS}")" == *" down --volumes --remove-orphans" ]]
}
