#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Checks a built virtual-evse image: the EVerest manager runs, every module
# that the rendered manager YAML uses is installed and finds all its shared
# libraries, the device model of OCPP 2.x is there, the broker runs, the name
# of the relay resolves, and vevse serve answers the gRPC API.
#
# Usage: image/check.sh <image>

set -euo pipefail

IMAGE="${1:?image}"

# The modules of render/templates/manager.yaml.tmpl, plus the API modules
# that the station API uses.
MODULES=(
	OCPPmulti EvseManager Auth YetiSimulator EvManager SlacSimulator
	EnergyNode EnergyManager EvseSecurity PersistentStore System EvAPI
	ocpp_consumer_API auth_token_provider_API evse_manager_consumer_API
	generic_error_raiser_API
)

docker run --rm --entrypoint manager "$IMAGE" --help >/dev/null
echo "ok: manager runs"

for module in "${MODULES[@]}"; do
	binary="/opt/everest/libexec/everest/modules/$module/$module"
	docker run --rm --entrypoint test "$IMAGE" -x "$binary"
	# The run-env-base entry point prints a banner on some architectures, so
	# bypass it: only ldd's output is checked. An ldd that fails ends this
	# script.
	libraries="$(docker run --rm --entrypoint ldd "$IMAGE" "$binary")"
	missing="$(grep 'not found' <<<"$libraries" || true)"
	if [ -n "$missing" ]; then
		echo "FAIL: module $module misses shared libraries:" >&2
		echo "$missing" >&2
		exit 1
	fi
	echo "ok: module $module"
done

for part in standardized/InternalCtrlr custom/EVSE_1 custom/Connector_1_1; do
	docker run --rm --entrypoint test "$IMAGE" \
		-f "/opt/everest/share/everest/modules/OCPP201/component_config/$part.json"
done
echo "ok: device model of OCPP 2.x"

docker run --rm --entrypoint sh "$IMAGE" -c 'mosquitto -h | head -1' | grep -q mosquitto
echo "ok: mosquitto runs"

# EVerest looks up this name when a station has a relay (internal/relay).
docker run --rm --entrypoint getent "$IMAGE" ahosts localhost:1.localhost |
	grep -q '^127\.0\.0\.1 '
echo "ok: names below .localhost are this host"

docker run --rm --entrypoint vevse "$IMAGE" --version

# vevse serve, the default command, answers the API: vevse version (a
# client) checks the server's API version.
name="vevse-check-$$"
docker run -d --rm --name "$name" "$IMAGE" >/dev/null
trap 'docker rm -f "$name" >/dev/null 2>&1 || true' EXIT
for _ in $(seq 1 30); do
	if docker exec "$name" vevse version >/dev/null 2>&1; then
		docker exec "$name" vevse version
		echo "ok: vevse serve answers"
		exit 0
	fi
	sleep 1
done
echo "FAIL: vevse serve does not answer within 30 s" >&2
docker logs "$name" >&2 || true
exit 1
