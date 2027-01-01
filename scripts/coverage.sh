#!/usr/bin/env bash
# Merges profiles of go test and fails if the coverage is below the floor.
#
#   scripts/coverage.sh <percent> <profile>...
set -euo pipefail

usage='usage: coverage.sh <percent> <profile>...'
floor=${1:?$usage}
shift
: "${1:?$usage}"

merged=$(mktemp)
trap 'rm -f "$merged"' EXIT
echo 'mode: atomic' >"$merged"
for profile in "$@"; do
	# Generated code does not count.
	awk '!/^mode:/ && !/\.pb\.go:/' "$profile" >>"$merged"
done

total=$(go tool cover -func="$merged" | awk '$1 == "total:" { sub(/%/, "", $NF); print $NF }')
echo "coverage ${total:?no statements in the profiles}%, required $floor%"
awk -v total="$total" -v floor="$floor" 'BEGIN { exit !(total + 0 >= floor + 0) }'
