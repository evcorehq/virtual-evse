#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Runs one OCPP 1.6 session on each of several stations at the same time,
# with one server and one container per station (vevse serve --backend
# docker, ADR 0015), against a CSMS that already runs on this host. Then it
# checks that no container is left.
#
# Usage: rig/stations.sh <out-dir>
#
# Settings (environment):
#   VEVSE_IMAGE   virtual-evse image (default virtual-evse:dev)
#   STATIONS      number of stations (default 3)
#   CSMS_URL      OCPP-J endpoint as a container sees it (default
#                 ws://host.docker.internal:9000/, the rig's engine)
#   CONTROL_URL   the target's control adapter (Octane control contract;
#                 default http://127.0.0.1:8100)
#   TOKEN         idTag, registered as Accepted (default AABBCCDD)

set -euo pipefail

OUT="$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)"
HERE="$(cd "$(dirname "$0")/.." && pwd)"

VEVSE_IMAGE="${VEVSE_IMAGE:-virtual-evse:dev}"
STATIONS="${STATIONS:-3}"
CSMS_URL="${CSMS_URL:-ws://host.docker.internal:9000/}"
CONTROL_URL="${CONTROL_URL:-http://127.0.0.1:8100}"
TOKEN="${TOKEN:-AABBCCDD}"
SERVER=127.0.0.1:50061
DATA="$OUT/data"

log() { echo "stations: $*"; }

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

check() { # station timeout steps
	"$OUT/sessioncheck" -timeout "$2" -want "$3" "$DATA/$1/ocpp-logs"
}

# session runs in a subshell of its own, so set -e ends only that station.
session() { # station
	cat >"$OUT/$1.json" <<JSON
{"ocppVersion":"1.6","stationId":"$1","csmsUrl":"$CSMS_URL","evses":1,
 "connectorType":"cType2","maxCurrentA":32,"vendor":"evcore","model":"virtual-evse",
 "firmwareVersion":"0.1"}
JSON
	vevse station start --profile "$OUT/$1.json"
	# A token presented before the station is online is authorized offline.
	check "$1" 120s BootNotification
	vevse evse plug-in --station "$1" --evse 1
	vevse token present --station "$1" --evse 1 --id "$TOKEN"
	check "$1" 60s Authorize,StartTransaction,MeterValues
	vevse evse unplug --station "$1" --evse 1
	check "$1" 60s StopTransaction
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

(cd "$HERE" && go build -o "$OUT/vevse" ./cmd/vevse &&
	go build -o "$OUT/sessioncheck" ./internal/cmd/sessioncheck)

put "/v1/id-tokens/$TOKEN" '{"status":"Accepted"}'

mkdir -p "$DATA"
"$OUT/vevse" serve --backend docker --image "$VEVSE_IMAGE" \
	--grpc "$SERVER" --data-dir "$DATA" >"$OUT/vevse.log" 2>&1 &
SERVE_PID=$!
for _ in $(seq 1 30); do
	vevse version >/dev/null 2>&1 && break
	sleep 1
done

pids=()
for number in $(seq 1 "$STATIONS"); do
	station="$(printf 'FLEET%03d' "$number")"
	put "/v1/stations/$station" '{"ocppVersion":"1.6"}'
	(session "$station") >"$OUT/$station.txt" 2>&1 &
	pids+=($!)
done

failed=0
for index in "${!pids[@]}"; do
	station="$(printf 'FLEET%03d' "$((index + 1))")"
	if wait "${pids[$index]}"; then
		log "$station: session complete"
	else
		log "$station: FAILED"
		failed=1
	fi
done

# The server stops its stations and removes their containers.
stop_server
left="$(docker ps --all --quiet --filter "label=dev.evcore.vevse.data-dir=$DATA")"
if [ -n "$left" ]; then
	log "FAILED: containers left: $left"
	failed=1
fi

exit "$failed"
