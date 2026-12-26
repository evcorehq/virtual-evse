#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Runs a fleet to its end, with one server and one container per station
# (vevse serve --backend docker, vevse fleet run, ADR 0015), against a CSMS
# that already runs on this host. It fails when a session fails, or when a
# container is left at the end.
#
# Usage: rig/fleet.sh <out-dir>
#
# Settings (environment):
#   VEVSE_IMAGE   virtual-evse image (default virtual-evse:dev)
#   STATIONS      number of stations (default 3)
#   SESSIONS      sessions per station (default 2)
#   RAMP          time over which the stations start (default 5s)
#   CSMS_URL      OCPP-J endpoint as a container sees it (default
#                 ws://host.docker.internal:9000/, the rig's engine)
#   CONTROL_URL   the target's control adapter (Octane control contract;
#                 default http://127.0.0.1:8100)

set -euo pipefail

OUT="$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)"
HERE="$(cd "$(dirname "$0")/.." && pwd)"

VEVSE_IMAGE="${VEVSE_IMAGE:-virtual-evse:dev}"
STATIONS="${STATIONS:-3}"
SESSIONS="${SESSIONS:-2}"
RAMP="${RAMP:-5s}"
CSMS_URL="${CSMS_URL:-ws://host.docker.internal:9000/}"
CONTROL_URL="${CONTROL_URL:-http://127.0.0.1:8100}"
SERVER=127.0.0.1:50061
DATA="$OUT/data"

log() { echo "fleet: $*"; }

vevse() { "$OUT/vevse" --server "$SERVER" "$@"; }

# put accepts 501 (not supported): a target that takes unknown stations
# may answer it to a station registration.
put() { # path body
	local code
	code="$(curl --silent --show-error --output "$OUT/control.txt" \
		--write-out '%{http_code}' --request PUT \
		--header 'Content-Type: application/json' --data "$2" "$CONTROL_URL$1")"
	case "$1:$code" in
	*:204 | /v1/stations/*:501) ;;
	*)
		log "PUT $1: HTTP $code: $(cat "$OUT/control.txt")" >&2
		return 1
		;;
	esac
}

SERVE_PID=""
stop_server() {
	[ -n "$SERVE_PID" ] || return 0
	kill "$SERVE_PID" 2>/dev/null || true
	wait "$SERVE_PID" || log "vevse serve ended with an error"
	SERVE_PID=""
}

cleanup() {
	status=$?
	stop_server
	if [ "$status" != 0 ]; then
		tail -n 50 "$OUT"/*.txt "$OUT/vevse.log" 2>/dev/null || true
	fi
}
trap cleanup EXIT

(cd "$HERE" && go build -o "$OUT/vevse" ./cmd/vevse)

cat >"$OUT/profile.json" <<JSON
{"ocppVersion":"1.6","stationId":"fleet","csmsUrl":"$CSMS_URL","evses":1,
 "connectorType":"cType2","maxCurrentA":32,"vendor":"evcore","model":"virtual-evse",
 "firmwareVersion":"0.1"}
JSON

# At 10x a session of 11 minutes takes a little more than 1 minute, so a
# meter value goes out.
cat >"$OUT/script.txt" <<'SCRIPT'
plug-in
wait 30s
token
wait-for ChargingStarted 60s
wait 11m
unplug
SCRIPT

vevse fleet list --profile "$OUT/profile.json" --count "$STATIONS" >"$OUT/list.txt"
while read -r station card; do
	put "/v1/stations/$station" '{"ocppVersion":"1.6"}'
	put "/v1/id-tokens/$card" '{"status":"Accepted"}'
done <"$OUT/list.txt"

mkdir -p "$DATA"
"$OUT/vevse" serve --backend docker --image "$VEVSE_IMAGE" \
	--grpc "$SERVER" --data-dir "$DATA" >"$OUT/vevse.log" 2>&1 &
SERVE_PID=$!
for _ in $(seq 1 30); do
	vevse version >/dev/null 2>&1 && break
	sleep 1
done

failed=0
vevse fleet run --profile "$OUT/profile.json" --count "$STATIONS" \
	--script "$OUT/script.txt" --sessions "$SESSIONS" --ramp "$RAMP" \
	--speed 10 --force | tee "$OUT/summary.txt" || failed=1

# The server stops its stations and removes their containers.
stop_server
left="$(docker ps --all --quiet --filter "label=dev.evcore.vevse.data-dir=$DATA")"
if [ -n "$left" ]; then
	log "FAILED: containers left: $left"
	failed=1
fi

exit "$failed"
