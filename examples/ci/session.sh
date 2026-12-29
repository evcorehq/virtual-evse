#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# One charging session against a CSMS, for a CI job that runs in the
# virtual-evse image (docs/ci.md). It fails when the CSMS does not accept the
# station or the card, or does not answer the start and the end of the
# transaction.
#
# Settings (environment):
#   CSMS_URL      address of the CSMS without the station identity, such as
#                 ws://csms:9000/ (required)
#   OCPP_VERSION  1.6 (default), 2.0.1 or 2.1
#   STATION       identity of the station (default cp001). The CSMS must know it
#   CARD          the RFID card (default AABBCCDD). The CSMS must accept it

set -euo pipefail

CSMS_URL="${CSMS_URL:?such as ws://csms:9000/}"
OCPP_VERSION="${OCPP_VERSION:-1.6}"
STATION="${STATION:-cp001}"
CARD="${CARD:-AABBCCDD}"

case "$OCPP_VERSION" in
1.6) started='"StartTransaction"' ended='"StopTransaction"' ;;
*) started='"eventType":"Started"' ended='"eventType":"Ended"' ;;
esac

work="$(mktemp -d)"
messages="$work/messages.txt"

cleanup() {
	status=$?
	if [ "$status" != 0 ]; then
		echo "--- OCPP messages"
		cat "$messages" 2>/dev/null || true
		# Why the station did not connect, such as an unknown identity.
		echo "--- connection of the station"
		grep -ahiE 'connect|websocket' "$work/stations/$STATION/everest.log" \
			2>/dev/null | tail -n 30 | cut -c 1-300 || true
		echo "--- vevse serve"
		tail -n 100 "$work/serve.log" 2>/dev/null || true
	fi
	kill "$serve" 2>/dev/null || true
	wait 2>/dev/null || true
}

# await repeats a command until it succeeds, for at most the given seconds.
await() { # seconds what command...
	local end=$((SECONDS + $1)) what="$2"
	shift 2
	until "$@"; do
		if [ "$SECONDS" -ge "$end" ]; then
			echo "FAIL: $what" >&2
			return 1
		fi
		sleep 1
	done
	echo "ok: $what"
}

# answered finds a request of the station, and the answer with the same id.
answered() { # text of the request
	local id
	id="$(grep -m 1 "> \[2,.*$1" "$messages" |
		sed 's/.*> \[2,"\([^"]*\)".*/\1/')" || return 1
	grep -qF "< [3,\"$id\"," "$messages"
}

accepted() { grep -q '< \[3,.*"status":"Accepted"' "$messages"; }

is_up() { vevse version >/dev/null 2>&1; }

vevse serve --data-dir "$work/stations" >"$work/serve.log" 2>&1 &
serve=$!
trap cleanup EXIT
await 30 "vevse serve is up" is_up

cat >"$work/station.json" <<JSON
{"ocppVersion": "$OCPP_VERSION", "stationId": "$STATION", "csmsUrl": "$CSMS_URL",
 "evses": 1, "connectorType": "cType2", "maxCurrentA": 32,
 "vendor": "evcore", "model": "virtual-evse", "firmwareVersion": "0.1"}
JSON
vevse station start --profile "$work/station.json"
vevse messages --station "$STATION" >"$messages" &

# A card before the boot would be accepted offline, without the CSMS.
await 120 "the CSMS answers BootNotification" answered '"BootNotification"'
await 120 "the CSMS accepts the station" accepted

cat >"$work/session.txt" <<'TXT'
plug-in
token
wait-for ChargingStarted 60s
wait 10s
unplug
TXT
vevse run "$work/session.txt" --station "$STATION" --id "$CARD"

await 60 "the CSMS answers the start of the transaction" answered "$started"
await 60 "the CSMS answers the end of the transaction" answered "$ended"
