#!/usr/bin/env bash
# Runs the runtime tests against rootless Docker inside a privileged container
# of docker:dind-rootless.
#
#   scripts/test-docker-rootless.sh [version]
#
# DOCKER is the command that runs that container. It has no cgroups of its own to
# delegate, so limits are left out here.
set -euo pipefail

version=${1:-29}
read -ra docker <<<"${DOCKER:-docker}"
name=tidefly-test-docker-rootless
root=$(cd "$(dirname "$0")/.." && pwd)
dir=$(mktemp -d)
chmod 755 "$dir"

cleanup() {
	[[ $? == 0 ]] || "${docker[@]}" logs --tail 30 "$name" 2>&1 || true
	"${docker[@]}" rm -f -v "$name" >/dev/null 2>&1 || true
	rm -rf "$dir"
}
trap cleanup EXIT

(cd "$root" && CGO_ENABLED=0 go test -c -o "$dir/runtime.test" ./tests/plane/runtime)
(cd "$root" && CGO_ENABLED=0 go test -c -o "$dir/agent.test" ./tests/agent)
(cd "$root" && CGO_ENABLED=0 go test -c -o "$dir/selfupdate.test" ./tests/plane/selfupdate)

"${docker[@]}" run -d --privileged --name "$name" -v "$dir:/p:ro" "docker:$version-dind-rootless" >/dev/null

env=(-e DOCKER_HOST=unix:///run/user/1000/docker.sock)
for _ in $(seq 100); do
	"${docker[@]}" exec "${env[@]}" "$name" docker info >/dev/null 2>&1 && break
	sleep 0.5
done
"${docker[@]}" exec "${env[@]}" "$name" docker info --format 'Docker {{.ServerVersion}} {{.SecurityOptions}}'

status=0
for suite in runtime agent selfupdate; do
	"${docker[@]}" exec "${env[@]}" -e TEST_RUNTIME=docker -e TEST_PRUNE=1 -e TEST_RUNTIME_NO_LIMITS=1 "$name" "/p/$suite.test" \
		-test.run='^(TestContract|TestStreamLogs|TestSwap|TestPrune)$' -test.timeout=5m -test.v || status=1
done
exit $status
