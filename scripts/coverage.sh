#!/usr/bin/env bash
# Merges profiles of go test and fails if the coverage is below the floor.
# On GitHub the coverage of each package goes to the summary of the run.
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

# The packages with the most statements left uncovered come first.
packages() {
	# A block is in the profiles once for every test binary that loads it.
	awk 'NR > 1 {
		statements[$1] = $2
		if ($3 > 0) hit[$1] = 1
	}
	END {
		for (block in statements) {
			package = block
			sub(/\/[^\/]*$/, "", package)
			sub(/^github\.com\/codifystudios\/tidefly\//, "", package)
			all[package] += statements[block]
			if (block in hit) covered[package] += statements[block]
		}
		for (package in all)
			printf "%d | %s | %.1f %% | %d |\n", all[package] - covered[package], package,
				100 * covered[package] / all[package], all[package]
	}' "$merged" | sort -t '|' -k1,1nr -k2,2 |
		awk -F ' [|] ' '{ printf "| %s | %s | %s %d |\n", $2, $3, $4, $1 }'
}

if [[ -n ${GITHUB_STEP_SUMMARY:-} ]]; then
	{
		echo "### Coverage $total %, required $floor %"
		echo
		echo '| Package | Covered | Statements | Uncovered |'
		echo '| --- | ---: | ---: | ---: |'
		packages
	} >>"$GITHUB_STEP_SUMMARY"
fi
awk -v total="$total" -v floor="$floor" 'BEGIN { exit !(total + 0 >= floor + 0) }'
