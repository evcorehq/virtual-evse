#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Records the OCPP messages behind the charts of the website: the four cars of
# rig/cars.yml at normal speed, and one session of each OCPP version. It takes
# about 15 minutes. See README.md.
#
# Usage: docs/recordings/record-data.sh <out-dir>
#
# It needs `vevse serve --backend docker` at VEVSE_SERVER, and a CSMS at
# CSMS_URL that accepts the seven stations and their card CARD.

set -euo pipefail

OUT="$(mkdir -p "${1:?out dir}" && cd "$1" && pwd)"
CSMS_URL="${CSMS_URL:-ws://host.docker.internal:9000/}"
CARD="${CARD:-AABBCCDD}"
cd "$(dirname "$0")/../.."

record() { # station version script speed
	local station="$1" watchers
	cat >"$OUT/$station.json" <<JSON
{"ocppVersion": "$2", "stationId": "$station", "csmsUrl": "$CSMS_URL",
 "evses": 1, "connectorType": "cType2", "maxCurrentA": 32,
 "vendor": "evcore", "model": "virtual-evse", "firmwareVersion": "0.1",
 "meterInterval": "10s"}
JSON
	vevse station start --profile "$OUT/$station.json" --relay
	vevse messages --station "$station" >"$OUT/$station.messages" &
	watchers=$!
	vevse events --station "$station" >"$OUT/$station.events" &
	watchers="$watchers $!"
	sleep 12 # a card before the boot would be accepted offline
	vevse run "$3" --station "$station" --id "$CARD" --speed "$4"
	sleep 8
	vevse station stop --station "$station"
	# shellcheck disable=SC2086 # two process ids
	wait $watchers || true
}

for car in commuter fast-stop plug-in-hybrid bad-signal; do
	# The steps of the car, without the comments of YAML.
	awk -v car="$car" '/^- name:/ { on = $3 == car }
		on && /^    - / { sub(/^    - /, ""); sub(/ *#.*/, ""); print }' \
		rig/cars.yml >"$OUT/$car.txt"
	record "$car" 1.6 "$OUT/$car.txt" 1 &
done
for version in 1.6 2.0.1 2.1; do
	record "session-${version//./}" "$version" examples/session.txt 10 &
done
wait
