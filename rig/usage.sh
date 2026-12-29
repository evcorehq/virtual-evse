#!/usr/bin/env bash
# SPDX-License-Identifier: MIT
#
# Measures what the stations of a fleet need, by OCPP version. fleet.sh calls
# it. The figures behind the safe number of stations come from it (package
# machine, ADR 0016 and ADR 0017).
#
# Usage: rig/usage.sh watch <data-dir> <list>   samples until it is stopped
#        rig/usage.sh report <samples>          prints a table
#   data-dir: the data folder of vevse serve, a label of its containers
#   list:     lines of station, card and OCPP version
#
# It reads the control groups (version 2) of the containers, which costs much
# less than docker stats with 100 containers. The memory leaves out the file
# cache that the kernel can take back, as docker stats does. The memory that
# the whole machine gave up holds more: the kernel, Docker and the CSMS.
#
# A sample has a line per version, tab-separated: seconds, version, stations,
# bytes, CPU microseconds since the start, and free bytes of the machine.

set -euo pipefail

# CGROUPS is another folder only in a trial of this script.
INTERVAL="${INTERVAL:-5}"
CGROUPS="${CGROUPS:-/sys/fs/cgroup}"

free_bytes() { awk '/^MemAvailable:/ { printf "%.0f", $2 * 1024 }' /proc/meminfo; }

# group prints the control group folder of a container, for the systemd and
# for the cgroupfs driver of Docker.
group() { # container id
	local folder
	for folder in "$CGROUPS/system.slice/docker-$1.scope" \
		"$CGROUPS/docker/$1"; do
		[ -d "$folder" ] && echo "$folder" && return
	done
}

# station prints version, bytes and microseconds of one container. A
# container that has gone prints nothing.
station() { # version folder
	cat "$2/memory.current" "$2/memory.stat" "$2/cpu.stat" 2>/dev/null |
		awk -v version="$1" '
			NR == 1 { bytes = $1 }
			$1 == "inactive_file" { bytes -= $2 }
			$1 == "usage_usec" { print version, bytes, $2 }' || true
}

watch() { # data-dir list
	local id name folder
	declare -A version folders
	while read -r name _ v; do version[$name]="$v"; done <"$2"

	# The free memory before the first station.
	printf '%s\tstart\t0\t0\t0\t%s\n' "$(date +%s)" "$(free_bytes)"
	while sleep "$INTERVAL"; do
		while read -r id name; do
			# The container that reads the machine has no station.
			[ -n "$name" ] && [ -z "${folders[$id]:-}" ] || continue
			folder="$(group "$id" || true)"
			[ -n "$folder" ] && folders[$id]="${version[$name]} $folder"
		done < <(docker ps --no-trunc \
			--filter "label=dev.evcore.vevse.data-dir=$1" \
			--format '{{.ID}} {{.Label "dev.evcore.vevse.station"}}')

		for id in "${!folders[@]}"; do
			# shellcheck disable=SC2086 # two words
			station ${folders[$id]}
		done | awk -v now="$(date +%s)" -v free="$(free_bytes)" '
			{ count[$1]++; bytes[$1] += $2; cpu[$1] += $3 }
			END {
				for (v in count)
					printf "%d\t%s\t%d\t%.0f\t%.0f\t%.0f\n",
						now, v, count[v], bytes[v], cpu[v], free
			}'
	done
}

# report counts only the samples with every station of a version. The memory is
# the highest average of a sample, and the CPU the average over these samples.
report() { # samples
	awk -F '\t' '
		function megabytes(size) { return sprintf("%.0f MB", size / 1048576) }
		BEGIN { form = "%-20s  %8s  %7s  %6s\n" }
		$2 == "start" { before = least = $6; next }
		{
			if ($6 < least) least = $6
			if ($3 > most[$2]) { most[$2] = $3; bytes[$2] = 0; from[$2] = $1; used[$2] = $5 }
			if ($3 < most[$2]) next
			if ($4 / $3 > bytes[$2]) bytes[$2] = $4 / $3
			last[$2] = $1; cpu[$2] = $5
		}
		END {
			printf form, "NEEDS OF A STATION", "STATIONS", "MEMORY", "CPU"
			for (v in most) {
				all += most[v]
				span = last[v] - from[v]
				share = span > 0 ? (cpu[v] - used[v]) / span / most[v] / 10000 : 0
				printf form, "OCPP " v, most[v], megabytes(bytes[v]), sprintf("%.1f %%", share) | "sort"
			}
			close("sort")
			if (!all) { print "no samples of a station" > "/dev/stderr"; exit 1 }
			printf form, "Machine, per station", all, megabytes((before - least) / all), ""
		}' "$1"
}

case "${1:-}" in
watch) watch "${2:?data dir}" "${3:?list}" ;;
report) report "${2:?samples}" ;;
*) echo "usage: usage.sh watch <data-dir> <list> | report <samples>" >&2; exit 2 ;;
esac
