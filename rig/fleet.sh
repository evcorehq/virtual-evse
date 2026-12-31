#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Runs a fleet to its end, with one server and one container per station
# (vevse serve --backend docker, vevse fleet run, ADR 0015), against a CSMS
# that already runs on this host. It fails when a session fails, or when a
# container is left at the end. At the end it prints what a station of each
# OCPP version needed (usage.sh).
#
# Usage: rig/fleet.sh <out-dir>
#
# Settings (environment):
#   VEVSE_IMAGE   virtual-evse image (default virtual-evse:dev)
#   OCPP          OCPP versions, which the stations take in sequence (default
#                 1.6,2.0.1,2.1)
#   PREFIX        start of each station identity (default fleet)
#   STATIONS      number of stations (default 3)
#   SESSIONS      sessions per station (default 2)
#   RANDOM_EVENTS random events, separated by semicolons, such as "20% reboot"
#                 (default none)
#   CARS          file with cars (ADR 0019), in place of the one script
#                 (default none)
#   SEED          seed of the cars and the random events (default: a new one)
#   RAMP          time over which the stations start (default 5s)
#   CHARGER       type of charger, such as ultra-350kw (ADR 0027, default none)
#   CSMS_URL      OCPP-J endpoint as a container sees it (default
#                 ws://host.docker.internal:9000/, the rig's engine)
#   CONTROL_URL   the target's control adapter (Octane control contract;
#                 default http://127.0.0.1:8100)
#   ENROL_ROOT_CA file with the root certificates of the target. With it the
#                 CSMS signs a certificate for each station, and the sessions
#                 run with security profile 3 (ADR 0026)
#   ENROL_CSMS_URL  the endpoint for security profile 2, when it is not
#                 CSMS_URL
#   ORGANIZATION  the operator that the target expects in a certificate
#                 (default evcore conformance rig)

set -euo pipefail

OUT="$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)"
HERE="$(cd "$(dirname "$0")/.." && pwd)"

VEVSE_IMAGE="${VEVSE_IMAGE:-virtual-evse:dev}"
OCPP="${OCPP:-1.6,2.0.1,2.1}"
PREFIX="${PREFIX:-fleet}"
STATIONS="${STATIONS:-3}"
SESSIONS="${SESSIONS:-2}"
RAMP="${RAMP:-5s}"
CSMS_URL="${CSMS_URL:-ws://host.docker.internal:9000/}"
CONTROL_URL="${CONTROL_URL:-http://127.0.0.1:8100}"
SERVER=127.0.0.1:50061
DATA="$OUT/data"
ENROL_ROOT_CA="${ENROL_ROOT_CA:+$(realpath "$ENROL_ROOT_CA")}"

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

USAGE_PID=""
stop_usage() {
	[ -n "$USAGE_PID" ] || return 0
	kill "$USAGE_PID" 2>/dev/null || true
	wait "$USAGE_PID" 2>/dev/null || true
	USAGE_PID=""
}

cleanup() {
	status=$?
	stop_usage
	stop_server
	if [ "$status" != 0 ]; then
		tail -n 50 "$OUT"/*.txt "$OUT/vevse.log" 2>/dev/null || true
	fi
}
trap cleanup EXIT

(cd "$HERE" && go build -o "$OUT/vevse" ./cmd/vevse)

# At 10x a session of 11 minutes takes a little more than 1 minute, so a
# meter value goes out.
cat >"$OUT/fleet.yml" <<YAML
profile:
  stationId: "$PREFIX"
  csmsUrl: "$CSMS_URL"
  evses: 1
  connectorType: cType2
  maxCurrentA: 32
  vendor: evcore
  model: virtual-evse
  firmwareVersion: 0.1
ocpp: "$OCPP"
count: $STATIONS
script:
  - plug-in
  - wait 30s
  - token
  - wait-for ChargingStarted 60s
  - wait 11m
  - unplug
sessions: $SESSIONS
ramp: $RAMP
speed: 10
force: true
YAML
if [ -n "$ENROL_ROOT_CA" ]; then
	sed -i.plain '/^profile:$/r /dev/stdin' "$OUT/fleet.yml" <<YAML
  securityProfile: 3
  organizationName: "${ORGANIZATION:-evcore conformance rig}"
  countryName: ES
YAML
	cat >>"$OUT/fleet.yml" <<YAML
csms-root-ca: "$ENROL_ROOT_CA"
enrol: "$CONTROL_URL"
YAML
	[ -z "${ENROL_CSMS_URL:-}" ] ||
		echo "enrol-csms-url: \"$ENROL_CSMS_URL\"" >>"$OUT/fleet.yml"
fi

[ -z "${CHARGER:-}" ] || echo "charger: $CHARGER" >>"$OUT/fleet.yml"

DRAWS=(--seed "${SEED:-0}")
if [ -n "${CARS:-}" ]; then
	DRAWS+=(--cars "$CARS")
fi
if [ -n "${RANDOM_EVENTS:-}" ]; then
	tr ';' '\n' <<<"$RANDOM_EVENTS" >"$OUT/random.txt"
	DRAWS+=(--random "$OUT/random.txt")
fi

vevse --output json fleet list --config "$OUT/fleet.yml" |
	jq --raw-output '.[] | [.station_id, .card, .ocpp_version] | @tsv' \
		>"$OUT/list.txt"
while read -r station card version; do
	# The enrolment registers its stations.
	[ -n "$ENROL_ROOT_CA" ] ||
		put "/v1/stations/$station" "{\"ocppVersion\":\"$version\"}"
	# An id token has a type in OCPP 2.x.
	case "$version" in
	1.6) type="" ;;
	*) type=',"type":"ISO14443"' ;;
	esac
	# The adapters since octaneadapters 0.6 need the OCPP version of a card,
	# and the older ones refuse it.
	put "/v1/id-tokens/$card" \
		"{\"status\":\"Accepted\",\"ocppVersion\":\"$version\"$type}" ||
		put "/v1/id-tokens/$card" "{\"status\":\"Accepted\"$type}"
done <"$OUT/list.txt"

mkdir -p "$DATA"
"$OUT/vevse" serve --backend docker --image "$VEVSE_IMAGE" \
	--grpc "$SERVER" --data-dir "$DATA" >"$OUT/vevse.log" 2>&1 &
SERVE_PID=$!
for _ in $(seq 1 30); do
	vevse version >/dev/null 2>&1 && break
	sleep 1
done

"$HERE/rig/usage.sh" watch "$DATA" "$OUT/list.txt" >"$OUT/usage.tsv" &
USAGE_PID=$!

failed=0
vevse fleet run --config "$OUT/fleet.yml" "${DRAWS[@]}" |
	tee "$OUT/summary.txt" || failed=1

# The transactions of the first stations that failed, as the CSMS saw them,
# and what EVerest logged about the connection.
if [ "$failed" != 0 ]; then
	awk 'seen && n++ < 4; /LAST ERROR/ { seen = 1 }' "$OUT/summary.txt" |
		while read -r station _; do
			log "messages of $station"
			find "$DATA" -path "*/$station/ocpp-logs/*.log" -print0 | sort -z |
				xargs -0 --no-run-if-empty awk 'BEGIN { RS = "" }
					/Transaction|BootNotif/ {
						gsub(/[ \n]+/, " ")
						print substr($0, 1, 900)
					}' || true
			log "connection of $station"
			find "$DATA" -path "*/$station/*everest.log" -print0 |
				xargs -0 --no-run-if-empty grep -ahiE 'connect|websocket' |
				tail -n 60 | cut -c1-300 || true
		done
fi

stop_usage
{
	echo
	"$HERE/rig/usage.sh" report "$OUT/usage.tsv"
} | tee -a "$OUT/summary.txt" || failed=1

# The server stops its stations and removes their containers.
stop_server
left="$(docker ps --all --quiet --filter "label=dev.evcore.vevse.data-dir=$DATA")"
if [ -n "$left" ]; then
	log "FAILED: containers left: $left"
	failed=1
fi

exit "$failed"
