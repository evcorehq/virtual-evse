#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Runs one full OCPP 1.6, 2.0.1 or 2.1 session of a virtual-evse station
# against a CSMS of the conformance rig (evcorehq/ocpp-conformance,
# rig/<target>/) and checks it in the station's OCPP message log:
# BootNotification, Authorize, StartTransaction, MeterValues and
# StopTransaction (in OCPP 2.x the TransactionEvents of these), each accepted
# or answered by the CSMS.
#
# Usage: rig/session.sh <target> <ocpp-conformance-dir> <out-dir>
#   target: citrineos-v2.1.0, engine, or none (a CSMS that already runs
#           at CSMS_URL; the conformance folder is then not read)
#
# Settings (environment):
#   VEVSE_IMAGE   virtual-evse image that runs vevse serve (default
#                 virtual-evse:dev). VEVSE_IMAGE=native runs vevse serve on
#                 this host instead, with EVerest in /opt/everest.
#   OCPP_VERSION  1.6 (default), 2.0.1 or 2.1
#   CSMS_URL      OCPP-J endpoint (default: the target's, see below)
#   CONTROL_URL   the target's control adapter (Octane control contract);
#                 empty skips the token step (default http://127.0.0.1:8100,
#                 or empty for the target none)
#   STATION_ID    station identity (default VEVSE16, VEVSE201 or VEVSE21)
#   TOKEN         idTag, registered as Accepted (default AABBCCDD)
#   KEEP_UP=1     leave the target running
#
# The station runs with the host network, so EVerest reaches the target on
# 127.0.0.1, and its broker takes port 1883 of the host. Never patches
# EVerest or the CSMS: the target is started from the rig's compose file.

set -euo pipefail

TARGET="${1:?target}"
RIG_DIR="${2:?ocpp-conformance dir}"
OUT="$(mkdir -p "${3:?out dir}" && cd "$3" && pwd)"
HERE="$(cd "$(dirname "$0")/.." && pwd)"

VEVSE_IMAGE="${VEVSE_IMAGE:-virtual-evse:dev}"
OCPP_VERSION="${OCPP_VERSION:-1.6}"
TOKEN="${TOKEN:-AABBCCDD}"
# START and STOP are the steps of the transaction, by the names of
# internal/cmd/sessioncheck. An id token has a type in OCPP 2.x.
case "$OCPP_VERSION" in
1.6)
	STATION_ID="${STATION_ID:-VEVSE16}"
	START=StartTransaction STOP=StopTransaction
	TOKEN_BODY='{"status":"Accepted"}'
	;;
2.0.1 | 2.1)
	STATION_ID="${STATION_ID:-VEVSE${OCPP_VERSION//./}}"
	START=TransactionStarted STOP=TransactionEnded
	TOKEN_BODY='{"status":"Accepted","type":"ISO14443"}'
	;;
*) echo "unknown OCPP version $OCPP_VERSION" >&2; exit 2 ;;
esac
DEFAULT_CONTROL=http://127.0.0.1:8100
case "$TARGET" in
citrineos-v2.1.0) DEFAULT_URL=ws://127.0.0.1:8081/ ;;
engine) DEFAULT_URL=ws://127.0.0.1:9000/ ;;
none) DEFAULT_URL="" DEFAULT_CONTROL="" ;;
*) echo "unknown target $TARGET" >&2; exit 2 ;;
esac
CONTROL_URL="${CONTROL_URL-$DEFAULT_CONTROL}"
CSMS_URL="${CSMS_URL:-$DEFAULT_URL}"
if [ -z "$CSMS_URL" ]; then
	echo "target none needs CSMS_URL" >&2
	exit 2
fi

# Each run has its own data folder, so no check reads the logs of a run before.
# What a container wrote there belongs to root, so the script cannot empty it.
mkdir -p "$OUT/data"
DATA="$(mktemp -d "$OUT/data/XXXXXX")"
rm -f "$OUT/steps.txt" "$OUT/result.txt"
LOGS="$DATA/$STATION_ID/ocpp-logs"
CONTAINER="vevse-session-$$"
SERVER=127.0.0.1:50051
COMPOSE=(docker compose --file "$RIG_DIR/rig/$TARGET/compose.yaml")

log() { echo "session: $*"; }

vevse() { "$OUT/vevse" --server "$SERVER" "$@"; }

# readable lets this user read the station folder. In the image, vevse
# serve runs as root and keeps the station folder private (0700).
readable() {
	if [ "$VEVSE_IMAGE" != native ]; then
		docker exec "$CONTAINER" chmod -R a+rX /var/lib/vevse 2>/dev/null || true
	fi
}

check() { # timeout steps: wait for the steps, and keep their lines
	readable
	(cd "$HERE" && go run ./internal/cmd/sessioncheck -ocpp "$OCPP_VERSION" -timeout "$1" -want "$2" "$LOGS") |
		tee -a "$OUT/steps.txt"
}

control() { # method path body: prints the HTTP status
	curl --silent --output "$OUT/control.txt" --write-out '%{http_code}' \
		--request "$1" --header 'Content-Type: application/json' \
		--data "$3" "$CONTROL_URL$2"
}

# report prints what a failed run needs in the job log, since an
# artifact is not always at hand.
report() {
	echo "::group::OCPP log of $STATION_ID"
	cat "$LOGS"/*.log 2>/dev/null | tail -n 200 || true
	echo "::endgroup::"
	echo "::group::vevse serve log"
	tail -n 100 "$OUT/vevse.log" 2>/dev/null || true
	echo "::endgroup::"
	if [ "$TARGET" != none ]; then
		echo "::group::target log"
		tail -n 200 "$OUT/target.log" 2>/dev/null || true
		echo "::endgroup::"
	fi
}

cleanup() {
	status=$?
	vevse station stop --station "$STATION_ID" >/dev/null 2>&1 || true
	readable
	if [ "$VEVSE_IMAGE" = native ]; then
		if [ -n "${SERVE_PID:-}" ]; then
			kill "$SERVE_PID" 2>/dev/null || true
			wait "$SERVE_PID" || log "vevse serve ended with an error"
		fi
	else
		docker logs "$CONTAINER" >"$OUT/vevse.log" 2>&1 || true
		docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
	fi
	# The upload-artifact action refuses a colon in a file name, and EVerest
	# names its logs by time stamp.
	for f in "$LOGS"/*:*; do
		[ -e "$f" ] && cp "$f" "$OUT/$(basename "${f//:/-}")"
	done
	if [ "$TARGET" != none ]; then
		"${COMPOSE[@]}" logs --no-color >"$OUT/target.log" 2>&1 || true
		[ "${KEEP_UP:-0}" = 1 ] || "${COMPOSE[@]}" down --volumes --remove-orphans >/dev/null 2>&1 || true
	fi
	[ "$status" = 0 ] || report
	true
}
trap cleanup EXIT

# 1. The vevse command (the native CLI), built from this checkout.
(cd "$HERE" && go build -o "$OUT/vevse" ./cmd/vevse)

# 2. The target, from the rig's compose file, from an empty database.
if [ "$TARGET" != none ]; then
	"${COMPOSE[@]}" down --volumes --remove-orphans >/dev/null 2>&1 || true
	# The compose files mount the TLS files of the rig.
	"$RIG_DIR/rig/make-certificates.sh" "$RIG_DIR/.cache/rig/tls"
	"${COMPOSE[@]}" up --detach --wait --build
	log "target $TARGET is up"
fi

# 3. The station and the token, through the control adapter (Octane
# control contract, version 1). Registering the station may answer 501
# (not supported) on a target that accepts unknown stations; the token
# must be provisioned.
if [ -n "$CONTROL_URL" ]; then
	status="$(control PUT "/v1/stations/$STATION_ID" "{\"ocppVersion\":\"$OCPP_VERSION\"}")"
	log "register station $STATION_ID: HTTP $status"
	case "$status" in 204 | 501) ;; *) cat "$OUT/control.txt" >&2; exit 1 ;; esac
	status="$(control PUT "/v1/id-tokens/$TOKEN" "$TOKEN_BODY")"
	log "token $TOKEN: HTTP $status"
	if [ "$status" != 204 ]; then
		cat "$OUT/control.txt" >&2
		exit 1
	fi
fi

# 4. vevse serve: in the image (the CLI on this host is a client of the
# server in the container), or on this host.
if [ "$VEVSE_IMAGE" = native ]; then
	"$OUT/vevse" serve --grpc "$SERVER" --data-dir "$DATA" \
		--broker "$(command -v mosquitto)" >"$OUT/vevse.log" 2>&1 &
	SERVE_PID=$!
else
	docker run --detach --name "$CONTAINER" --network host \
		--volume "$DATA:/var/lib/vevse" "$VEVSE_IMAGE" \
		vevse serve --grpc "$SERVER" --data-dir /var/lib/vevse >/dev/null
fi
for _ in $(seq 1 30); do
	vevse version >/dev/null 2>&1 && break
	sleep 1
done
vevse version

# 5. The session, in physical terms.
cat >"$OUT/profile.json" <<JSON
{"ocppVersion":"$OCPP_VERSION","stationId":"$STATION_ID","csmsUrl":"$CSMS_URL","evses":1,
 "connectorType":"cType2","maxCurrentA":32,"vendor":"evcore","model":"virtual-evse",
 "firmwareVersion":"0.1"}
JSON
vevse station start --profile "$OUT/profile.json"
vevse events --station "$STATION_ID" >"$OUT/events.txt" 2>&1 &
# A token presented before the station is online is authorized offline,
# without Authorize, so wait for the accepted boot first.
check 120s BootNotification
vevse evse plug-in --station "$STATION_ID" --evse 1
vevse token present --station "$STATION_ID" --evse 1 --id "$TOKEN"
check 60s "Authorize,$START,MeterValues"
sleep 10
vevse evse unplug --station "$STATION_ID" --evse 1
# Stop only after the end of the transaction is answered: a stop right after
# the unplug keeps it queued until the next boot (docs/upstream.md).
check 60s "$STOP"

# 6. Faults. Those of the connector lock use an internal topic of EVerest
# (ADR 0025), so an upgrade of EVerest must show that they still arrive.
reported() { # text: wait until the station has sent it
	for _ in $(seq 1 30); do
		readable
		grep -qrF "$1" "$LOGS" && return
		sleep 1
	done
	log "the station does not report $1"
	return 1
}
for fault in "emergency-stop CX008" "lock-stuck CX001" \
	"lock-forced ConnectorLockUnexpectedOpen"; do
	read -r name code <<<"$fault"
	vevse fault raise "$name" --station "$STATION_ID" --evse 1
	reported "$code"
	vevse fault clear "$name" --station "$STATION_ID" --evse 1
done

# 7. The whole session.
log "result of OCPP $OCPP_VERSION against $TARGET ($CSMS_URL)"
check 0s "BootNotification,Authorize,$START,MeterValues,$STOP" >"$OUT/result.txt"
cat "$OUT/result.txt"
