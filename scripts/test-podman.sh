#!/usr/bin/env bash
# Runs the runtime tests against a Podman version, rootful or rootless, inside a
# privileged container of quay.io/podman/stable.
#
#   scripts/test-podman.sh v5.8
#   scripts/test-podman.sh v6.2-rootless
#
# PODMAN is the command that runs that container: "podman" or "sudo podman".
set -euo pipefail

target=${1:?usage: test-podman.sh <version>[-rootless]}
version=${target%-rootless}
read -ra podman <<<"${PODMAN:-podman}"
name=tidefly-test-$target
root=$(cd "$(dirname "$0")/.." && pwd)
dir=$(mktemp -d)
chmod 755 "$dir"

cleanup() {
	"${podman[@]}" rm -f -v -t 5 "$name" >/dev/null 2>&1 || true
	rm -rf "$dir"
}
trap cleanup EXIT

(cd "$root" && CGO_ENABLED=0 go test -c -o "$dir/runtime.test" ./tests/plane/runtime)
(cd "$root" && CGO_ENABLED=0 go test -c -o "$dir/agent.test" ./tests/agent)
(cd "$root" && CGO_ENABLED=0 go test -c -o "$dir/selfupdate.test" ./tests/plane/selfupdate)
# The image is set up for nesting without cgroups and on the host network. The
# tests need both as on a real host.
cat >"$dir/containers.conf" <<'CONF'
[containers]
netns = "bridge"
cgroups = "enabled"
cgroupns = "private"

[engine]
cgroup_manager = "systemd"

[network]
firewall_driver = "nftables"
CONF
chmod 644 "$dir/containers.conf"

"${podman[@]}" run -d --rm --privileged --systemd=always --name "$name" \
	-v "$dir:/p:ro" "quay.io/podman/stable:$version" /usr/sbin/init >/dev/null

wait_for() {
	for _ in $(seq 200); do
		"$@" >/dev/null 2>&1 && return 0
		sleep 0.3
	done
	echo "timed out waiting for: $*" >&2
	return 1
}
booted() {
	local state
	state=$("${podman[@]}" exec "$name" systemctl is-system-running || true)
	[[ $state == running || $state == degraded ]]
}
wait_for booted
"${podman[@]}" exec "$name" mount --make-rshared /

env=(-e CONTAINERS_CONF_OVERRIDE=/p/containers.conf -e XDG_RUNTIME_DIR=/run)
if [[ $target == *-rootless ]]; then
	# The image comes with the user "podman", which gets its own systemd.
	"${podman[@]}" exec "$name" loginctl enable-linger podman
	wait_for "${podman[@]}" exec "$name" test -S /run/user/1000/bus
	env=(-u podman -e HOME=/home/podman -e XDG_RUNTIME_DIR=/run/user/1000
		-e DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/1000/bus
		-e CONTAINERS_CONF_OVERRIDE=/p/containers.conf)
fi

"${podman[@]}" exec "${env[@]}" -d "$name" podman system service --time=0 unix:///tmp/podman.sock
wait_for "${podman[@]}" exec "$name" test -S /tmp/podman.sock

status=0
for suite in runtime agent selfupdate; do
	"${podman[@]}" exec "${env[@]}" -e TEST_RUNTIME=podman -e TEST_PRUNE=1 -e TEST_RUNTIME_SOCKET=/tmp/podman.sock \
		"$name" "/p/$suite.test" -test.run='^(TestContract|TestStreamLogs|TestSwap|TestPrune)$' -test.timeout=5m -test.v || status=1
done
# The same contract over the calls a plane sends to a worker.
"${podman[@]}" exec "${env[@]}" -e TEST_RUNTIME=podman -e TEST_RUNTIME_REMOTE=1 -e TEST_RUNTIME_SOCKET=/tmp/podman.sock \
	"$name" /p/runtime.test -test.run='^TestContract$' -test.timeout=5m -test.v || status=1
exit $status
