#!/bin/sh
# SPDX-License-Identifier: MIT
#
# Entry point of the EVerest manager container in the spike. It limits the
# OCPP 2.x versions that EVerest offers, then runs the CitrineOS start script.
#
# CitrineOS's start.sh sets only ocppVersion in NetworkConnectionProfiles.
# EVerest offers the WebSocket subprotocols from
# InternalCtrlr.SupportedOcppVersions, which lists ocpp2.1 and ocpp2.0.1, and
# CitrineOS picks ocpp2.1. So a 2.0.1 run connected with 2.1 (seen
# 2026-12-02). This sets SupportedOcppVersions to the one version asked for.
set -eu

case "${OCPP_VERSION:-}" in
2.0.1) WANT=ocpp2.0.1 ;;
2.1) WANT=ocpp2.1 ;;
*) WANT= ;;
esac

if [ -n "$WANT" ]; then
	for f in /ext/dist/share/everest/modules/OCPP201/component_config/standardized/InternalCtrlr.json; do
		[ -f "$f" ] || continue
		jq --arg v "$WANT" '
		  if .properties.SupportedOcppVersions then
		    (.properties.SupportedOcppVersions.attributes[]
		      | select(.type == "Actual") | .value) = $v
		  else . end' "$f" >/tmp/internalctrlr.json
		cat /tmp/internalctrlr.json >"$f"
		echo "spike: $f SupportedOcppVersions:"
		jq -c '.properties.SupportedOcppVersions.attributes' "$f" || true
	done
	if [ -f /tmp/config.json ]; then
		jq --arg v "$WANT" '
		  map(if .name == "InternalCtrlr" and .variables.SupportedOcppVersions
		      then .variables.SupportedOcppVersions.attributes.Actual = $v
		      else . end)' /tmp/config.json >/tmp/config_spike.json
		cat /tmp/config_spike.json >/tmp/config.json
		echo "spike: /tmp/config.json SupportedOcppVersions:"
		jq -c '.[] | select(.name == "InternalCtrlr") | .variables.SupportedOcppVersions' /tmp/config.json || true
	fi
fi

exec /tmp/start.sh
