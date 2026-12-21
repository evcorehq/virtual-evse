#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Checks a built virtual-evse image: the EVerest manager runs, every module
# that the rendered manager YAML uses is installed and finds all its shared
# libraries, and the broker runs.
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
	# bypass it: only ldd's output is checked.
	missing="$(docker run --rm --entrypoint ldd "$IMAGE" "$binary" | grep 'not found' || true)"
	if [ -n "$missing" ]; then
		echo "FAIL: module $module misses shared libraries:" >&2
		echo "$missing" >&2
		exit 1
	fi
	echo "ok: module $module"
done

docker run --rm --entrypoint sh "$IMAGE" -c 'mosquitto -h | head -1' | grep -q mosquitto
echo "ok: mosquitto runs"
