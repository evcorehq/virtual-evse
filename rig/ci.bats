#!/usr/bin/env bats
# SPDX-License-Identifier: MIT
#
# Tests of examples/ci/session.sh with a stand-in for vevse. The Session
# workflow runs it with a real station.

setup() {
  SCRIPT="${BATS_TEST_DIRNAME}/../examples/ci/session.sh"
  BIN="${BATS_TEST_TMPDIR}/bin"
  mkdir -p "${BIN}"
  export CALLS="${BATS_TEST_TMPDIR}/calls.txt" MESSAGES CSMS_URL=ws://csms/
  # A short sleep, so that the tests do not wait.
  printf '#!/bin/sh\nexec /bin/sleep 0.1\n' >"${BIN}/sleep"
  cat >"${BIN}/vevse" <<'SH'
#!/bin/sh
case "$*" in
serve*) exec /bin/sleep 60 ;;
"station start"*)
  cat "$4" >>"$CALLS"
  mkdir -p "${4%/*}/stations/cp001"
  echo "Failed to connect: 401" >"${4%/*}/stations/cp001/everest.log" ;;
messages*) echo "$MESSAGES" ;;
run*) echo "$*" >>"$CALLS"; exit "${RUN:-0}" ;;
esac
SH
  chmod +x "${BIN}/sleep" "${BIN}/vevse"
  PATH="${BIN}:${PATH}"
  BOOT='cp001 > [2,"1","BootNotification",{}]
cp001 < [3,"1",{"status":"Accepted"}]'
}

@test "a session with every answer succeeds" {
  MESSAGES="${BOOT}
cp001 > [2,\"2\",\"StartTransaction\",{}]
cp001 < [3,\"2\",{}]
cp001 > [2,\"3\",\"StopTransaction\",{}]
cp001 < [3,\"3\",{}]"
  run bash "${SCRIPT}"
  [ "${status}" -eq 0 ]
  [ "${lines[-1]}" = "ok: the CSMS answers the end of the transaction" ]
  grep -q '"csmsUrl": "ws://csms/"' "${CALLS}"
  grep -q -- '--station cp001 --id AABBCCDD' "${CALLS}"
}

@test "OCPP 2.x has the start and the end in TransactionEvent" {
  MESSAGES="${BOOT}
cp001 > [2,\"2\",\"TransactionEvent\",{\"eventType\":\"Started\"}]
cp001 < [3,\"2\",{}]
cp001 > [2,\"3\",\"TransactionEvent\",{\"eventType\":\"Ended\"}]
cp001 < [3,\"3\",{}]"
  OCPP_VERSION=2.1 run bash "${SCRIPT}"
  [ "${status}" -eq 0 ]
  grep -q '"ocppVersion": "2.1"' "${CALLS}"
}

@test "a refused card fails and shows the messages" {
  MESSAGES="${BOOT}"
  RUN=1 run bash "${SCRIPT}"
  [ "${status}" -eq 1 ]
  [[ "${output}" == *"--- OCPP messages"*BootNotification* ]]
  [[ "${output}" == *"Failed to connect: 401"* ]]
}

@test "the address of the CSMS is required" {
  unset CSMS_URL
  run bash "${SCRIPT}"
  [ "${status}" -ne 0 ]
  [[ "${output}" == *CSMS_URL* ]]
}
