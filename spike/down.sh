#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Stop the spike containers (EVerest and CitrineOS) and delete their volumes.
# Usage: spike/down.sh <citrineos-server-dir>
set -uo pipefail
CSMS_DIR="$(cd "${1:?citrineos-server dir}" && pwd)"
CORE="$CSMS_DIR/citrineos-core"
docker compose -p everest -f "$CORE/apps/ocpp-server/everest/docker-compose.yml" down -v
docker compose -f "$CORE/docker-compose.yml" -f "$CSMS_DIR/docker-compose.pin.yml" down -v
