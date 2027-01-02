#!/usr/bin/env sh
# =============================================================================
# Tidefly Agent Installer
# Supports: rootful and rootless Docker and Podman with nftables
# =============================================================================
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/codifystudios/tidefly/main/scripts/install-agent.sh \
#     | sudo PLANE_TOKEN=tfy_reg_xxx PLANE_ENDPOINT=dashboard.example.com:7443 sh
#
# For the rootless runtime of a user add AGENT_USER=name. Root only sets up the
# firewall and lets the services of that user start at boot, the agent runs as
# the user. Rootless Docker needs version 29.5 or newer.
#
# To remove the agent again: ... | sudo sh -s -- uninstall
# =============================================================================
set -eu
# The braces make the shell read all of the script before it runs any of it.
{

IMAGE="ghcr.io/codifystudios/tidefly-agent"
TAG="${TIDEFLY_VERSION:-latest}"
# Images are tagged without the "v" of the release.
TAG="${TAG#v}"
CONTAINER_NAME="tidefly-agent"
SYSTEM_DIR="/etc/tidefly-agent"
CONFIG_DIR="$SYSTEM_DIR"
RULES_FILE="$SYSTEM_DIR/firewall.nft"
# Holds the user of a rootless installation.
USER_FILE="$SYSTEM_DIR/user"
# Where the agent accepts Traefik (see internal/workerlink) and the ports of the
# containers (see internal/plane/nodes). TLS protects the first and the second
# listen on 127.0.0.1 only; the firewall is a second layer for both, since Docker
# before 28 lets neighbours in the network reach such ports.
WORKER_PORTS="{ 7444, 20000-29999 }"

# ── Colors ────────────────────────────────────────────────────────────────────
RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; BLUE='\033[0;34m'; NC='\033[0m'
info()    { printf "${BLUE}[tidefly]${NC} %s\n" "$*"; }
success() { printf "${GREEN}[tidefly]${NC} %s\n" "$*"; }
warn()    { printf "${YELLOW}[tidefly]${NC} %s\n" "$*"; }
error()   { printf "${RED}[tidefly]${NC} %s\n" "$*" >&2; exit 1; }

# ── Root check ────────────────────────────────────────────────────────────────
[ "$(id -u)" -eq 0 ] || error "Run as root: sudo sh"

# ── Whose runtime ─────────────────────────────────────────────────────────────
installed=""
[ ! -f "$USER_FILE" ] || installed="$(cat "$USER_FILE")"
AGENT_USER="${AGENT_USER:-$installed}"
AGENT_UID=""
if [ -n "$AGENT_USER" ]; then
  [ -z "$installed" ] || [ "$installed" = "$AGENT_USER" ] \
    || error "The agent is installed for the user $installed"
  [ -n "$installed" ] || [ ! -f "$SYSTEM_DIR/.env" ] \
    || error "A rootful agent is installed here, remove it first"
  AGENT_UID="$(id -u "$AGENT_USER")" || error "There is no user $AGENT_USER"
  [ "$AGENT_UID" -ne 0 ] || error "AGENT_USER is for a user other than root"
  USER_HOME="$(getent passwd "$AGENT_USER" | cut -d: -f6)"
  RUN_DIR="/run/user/$AGENT_UID"
  CONFIG_DIR="$USER_HOME/.config/tidefly-agent"
fi
ENV_FILE="$CONFIG_DIR/.env"

# Runs a command as the user the agent belongs to, root without AGENT_USER.
asuser() {
  if [ -z "$AGENT_USER" ]; then "$@"; return; fi
  runuser -u "$AGENT_USER" -- env HOME="$USER_HOME" XDG_RUNTIME_DIR="$RUN_DIR" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=$RUN_DIR/bus" DOCKER_HOST="unix://$RUN_DIR/docker.sock" \
    PATH="$USER_HOME/bin:$PATH" "$@"
}

# ── Uninstall ─────────────────────────────────────────────────────────────────
# The counterpart of "tidefly-installer uninstall": the agent, what Tidefly
# deployed here and the settings go, volumes with their data stay.
uninstall() {
  if [ "${1:-}" != "--yes" ]; then
    info "This removes the agent, every service Tidefly deployed here and the settings of the agent."
    { printf 'Type "yes" to go on: ' > /dev/tty && read -r answer < /dev/tty; } 2> /dev/null \
      || error "Without a terminal uninstall needs --yes: sudo sh -s -- uninstall --yes"
    [ "$answer" = "yes" ] || error "Nothing was removed"
  fi

  if [ -n "$AGENT_USER" ]; then
    cd /
    systemctl start "user@$AGENT_UID.service" || error "The services of $AGENT_USER do not start"
    asuser systemctl --user disable --now tidefly-agent.service > /dev/null 2>&1 || true
    asuser rm -f "$USER_HOME/.config/systemd/user/tidefly-agent.service"
    asuser systemctl --user daemon-reload > /dev/null 2>&1 || true
  elif command -v systemctl > /dev/null 2>&1; then
    systemctl disable --now tidefly-agent.service > /dev/null 2>&1 || true
    rm -f /etc/systemd/system/tidefly-agent.service
  fi

  for rt in docker podman; do
    asuser "$rt" info > /dev/null 2>&1 || continue
    # The agent first, so that the plane does not deploy anew what goes next.
    for c in "${CONTAINER_NAME}_updater" "$CONTAINER_NAME"; do
      ! asuser "$rt" inspect "$c" > /dev/null 2>&1 || asuser "$rt" rm -f -v "$c" > /dev/null
    done
    for image in $(asuser "$rt" images --format '{{.Repository}}:{{.Tag}}' | grep '/tidefly-agent:' || true); do
      asuser "$rt" rmi "$image" > /dev/null 2>&1 || true
    done
    if asuser "$rt" inspect tidefly_backend > /dev/null 2>&1; then
      warn "The plane runs here too, its services stay"
      continue
    fi
    info "Removing the services and networks of Tidefly from $rt..."
    for label in tidefly.service tidefly.gateway; do
      for id in $(asuser "$rt" ps -a --filter "label=$label" --format '{{.ID}}'); do
        asuser "$rt" rm -f "$id" > /dev/null || warn "Container $id stays"
      done
    done
    for network in $(asuser "$rt" network ls --format '{{.Name}}' | grep '^tidefly_' || true); do
      asuser "$rt" network rm "$network" > /dev/null || warn "Network $network stays"
    done
  done

  if command -v systemctl > /dev/null 2>&1; then
    systemctl disable --now tidefly-agent-firewall.service > /dev/null 2>&1 || true
    rm -f /etc/systemd/system/tidefly-agent-firewall.service
    systemctl daemon-reload
  fi
  ! command -v nft > /dev/null 2>&1 || nft delete table inet tidefly_agent > /dev/null 2>&1 || true

  [ -z "$AGENT_USER" ] || asuser rm -rf "$CONFIG_DIR"
  rm -rf "$SYSTEM_DIR"
  success "The Tidefly agent is removed. Delete this server under Servers in the dashboard."
}

case "${1:-}" in
  "") ;;
  uninstall) uninstall "${2:-}"; exit 0 ;;
  *) error "Unknown argument $1" ;;
esac

# ── Validate required inputs ──────────────────────────────────────────────────
[ -n "${PLANE_ENDPOINT:-}" ] || error "PLANE_ENDPOINT is required (e.g. dashboard.example.com:7443)"
# A registered worker needs no new token to be set up again.
[ -n "${PLANE_TOKEN:-}" ] || asuser test -f "$CONFIG_DIR/client.crt" \
  || error "PLANE_TOKEN is required — generate one in Tidefly UI → Servers → Add Server"

# ── Detect container runtime ──────────────────────────────────────────────────
if [ -z "$AGENT_USER" ]; then
  if command -v docker > /dev/null 2>&1 && docker info > /dev/null 2>&1; then
    RUNTIME="docker"
    SOCKET="/var/run/docker.sock"
  elif command -v podman > /dev/null 2>&1 && podman info > /dev/null 2>&1; then
    RUNTIME="podman"
    SOCKET="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/podman/podman.sock"
    if [ "$(id -u)" -eq 0 ]; then
      SOCKET="/run/podman/podman.sock"
    fi
    # Podman serves its API only if the socket is on.
    if [ ! -S "$SOCKET" ] && command -v systemctl > /dev/null 2>&1; then
      systemctl enable --now podman.socket > /dev/null 2>&1 || true
    fi
    [ -S "$SOCKET" ] || error "No Podman socket at $SOCKET. Start it: systemctl enable --now podman.socket"
  else
    error "Docker or Podman is required. Install one first:
  Docker: https://docs.docker.com/engine/install/
  Podman: https://podman.io/getting-started/installation"
  fi
else
  command -v runuser > /dev/null 2>&1 && command -v loginctl > /dev/null 2>&1 \
    || error "A rootless installation needs systemd and runuser"
  cd /
  # Without this the services of the user only run while it is logged in.
  loginctl enable-linger "$AGENT_USER" || error "Lingering cannot be enabled for $AGENT_USER"
  systemctl start "user@$AGENT_UID.service" || error "The services of $AGENT_USER do not start"
  n=0
  while [ ! -S "$RUN_DIR/bus" ] && [ "$n" -lt 30 ]; do sleep 1; n=$((n + 1)); done

  version="$(asuser docker info --format '{{.ServerVersion}} {{.SecurityOptions}}' 2> /dev/null)" || version=""
  case "$version" in
    *name=rootless*)
      RUNTIME="docker"
      SOCKET="$RUN_DIR/docker.sock"
      # Before 29.5 the host network of a container is not the one of the server.
      version="${version%% *}"
      [ "$(printf '29.5\n%s\n' "$version" | sort -V | head -n 1)" = "29.5" ] \
        || error "The plane cannot reach rootless Docker $version, 29.5 or newer is needed"
      RUNTIME_UNIT="docker.service"
      asuser systemctl --user enable docker.service > /dev/null 2>&1 \
        || error "Rootless Docker has no service that starts it, see https://docs.docker.com/engine/security/rootless/"
      ;;
    *)
      [ "$(asuser podman info --format '{{.Host.Security.Rootless}}' 2> /dev/null)" = "true" ] \
        || error "$AGENT_USER has no rootless Docker or Podman that runs"
      RUNTIME="podman"
      SOCKET="$RUN_DIR/podman/podman.sock"
      RUNTIME_UNIT="podman.socket"
      asuser systemctl --user enable --now podman.socket > /dev/null 2>&1 || true
      # Brings the containers of the services back after a reboot.
      asuser systemctl --user enable podman-restart.service > /dev/null 2>&1 \
        || warn "podman-restart.service is not enabled, containers stay stopped after a reboot"
      ;;
  esac
  [ -S "$SOCKET" ] || error "No socket of the runtime at $SOCKET"
fi

info "Using runtime: $RUNTIME${AGENT_USER:+ of $AGENT_USER}"

# ── Create config dir ─────────────────────────────────────────────────────────
mkdir -p "$SYSTEM_DIR"
chmod 700 "$SYSTEM_DIR"
# Root writes nothing into a directory of the user: it edits a copy, which the
# user puts in place. The firewall reads nothing the user can write.
WORK_ENV="$ENV_FILE"
ADDRESS_FILE="$ENV_FILE"
if [ -n "$AGENT_USER" ]; then
  echo "$AGENT_USER" > "$USER_FILE"
  asuser mkdir -p "$CONFIG_DIR"
  asuser chmod 700 "$CONFIG_DIR"
  work="$(mktemp -d)"
  trap 'rm -rf "$work"' EXIT
  WORK_ENV="$work/env"
  ! asuser test -f "$ENV_FILE" || asuser cat "$ENV_FILE" > "$WORK_ENV"
  ADDRESS_FILE="$SYSTEM_DIR/firewall.env"
  touch "$ADDRESS_FILE"
fi

# ── Generate .env ─────────────────────────────────────────────────────────────
if [ -f "$WORK_ENV" ]; then
  warn "Config already exists at $ENV_FILE"
  # An explicitly-passed PLANE_TOKEN means the operator wants to
  # (re-)register — e.g. after the Plane's CA was rotated/reset and the
  # agent's existing certs no longer validate. Update the token (and
  # endpoint, in case that changed too) in place rather than silently
  # keeping the stale one.
  if [ -n "${PLANE_TOKEN:-}" ]; then
    info "Updating PLANE_TOKEN in existing config"
    tmp_env="$(mktemp)"
    awk -v tok="$PLANE_TOKEN" '
      /^PLANE_TOKEN=/ { print "PLANE_TOKEN=" tok; next }
      { print }
    ' "$WORK_ENV" > "$tmp_env"
    mv "$tmp_env" "$WORK_ENV"
    chmod 600 "$WORK_ENV"
  fi
  if [ -n "${AGENT_ADDRESS:-}" ]; then
    tmp_env="$(mktemp)"
    { grep -v '^AGENT_ADDRESS=' "$WORK_ENV"; echo "AGENT_ADDRESS=${AGENT_ADDRESS}"; } > "$tmp_env"
    mv "$tmp_env" "$WORK_ENV"
    chmod 600 "$WORK_ENV"
  fi
  if [ -n "${PLANE_ENDPOINT:-}" ]; then
    tmp_env="$(mktemp)"
    awk -v ep="$PLANE_ENDPOINT" '
      /^PLANE_ENDPOINT=/ { print "PLANE_ENDPOINT=" ep; next }
      { print }
    ' "$WORK_ENV" > "$tmp_env"
    mv "$tmp_env" "$WORK_ENV"
    chmod 600 "$WORK_ENV"
  fi
else
  AGENT_ID=""
  if [ -f /proc/sys/kernel/random/uuid ]; then
    AGENT_ID="$(cat /proc/sys/kernel/random/uuid)"
  elif command -v uuidgen > /dev/null 2>&1; then
    AGENT_ID="$(uuidgen)"
  else
    AGENT_ID="$(od -An -tx1 /dev/urandom | head -4 | tr -d ' \n' | sed 's/\(.\{8\}\)\(.\{4\}\)\(.\{4\}\)\(.\{4\}\)\(.\{12\}\).*/\1-\2-\3-\4-\5/')"
  fi

  AGENT_NAME="${AGENT_NAME:-$(uname -n)}"
  RUNTIME_SOCKET="$SOCKET"

  cat > "$WORK_ENV" << EOF
# Tidefly Agent Configuration
# Generated by installer on $(date -u +"%Y-%m-%dT%H:%M:%SZ")

# ── Agent Identity ─────────────────────────────────────────────
AGENT_ID=${AGENT_ID}
AGENT_NAME=${AGENT_NAME}
AGENT_VERSION=${TAG}
AGENT_ENV_FILE=${ENV_FILE}
# Where the plane reaches this server, if not as it connects.
AGENT_ADDRESS=${AGENT_ADDRESS:-}

# ── Plane Connection ───────────────────────────────────────────
PLANE_ENDPOINT=${PLANE_ENDPOINT}
PLANE_TOKEN=${PLANE_TOKEN:-}
PLANE_HTTP_ENDPOINT=${PLANE_HTTP_ENDPOINT:-}

# ── Certificate Paths ──────────────────────────────────────────
PLANE_CERT_FILE=${CONFIG_DIR}/client.crt
PLANE_KEY_FILE=${CONFIG_DIR}/client.key
PLANE_CA_FILE=${CONFIG_DIR}/ca.crt

# ── Runtime ────────────────────────────────────────────────────
RUNTIME_TYPE=${RUNTIME}
RUNTIME_SOCKET=${RUNTIME_SOCKET}

# ── Logging ────────────────────────────────────────────────────
LOG_LEVEL=info
EOF
  chmod 600 "$WORK_ENV"
  success "Config written to $ENV_FILE"
fi

if [ -n "$AGENT_USER" ]; then
  # Through stdin, so that the token shows in no process list.
  asuser sh -c 'umask 077; cat > "$1"' sh "$ENV_FILE" < "$WORK_ENV"
fi

# ── Let only the plane reach the agent ─────────────────────────────────
# A table of its own, ahead of the address translation of Docker and Podman.
write_rules() {
  v4="" v6=""
  for a in $1; do
    case "$a" in
      *:*) v6="${v6:+$v6, }$a" ;;
      *)   v4="${v4:+$v4, }$a" ;;
    esac
  done
  {
    echo "table inet tidefly_agent"
    echo "delete table inet tidefly_agent"
    echo "table inet tidefly_agent {"
    echo "  chain workers {"
    echo "    type filter hook prerouting priority mangle; policy accept;"
    echo '    iif "lo" accept'
    echo "    ct state established,related accept"
    echo "    fib daddr type != local accept"
    echo "    meta l4proto != { tcp, udp } accept"
    echo "    th dport != $WORKER_PORTS accept"
    if [ -n "$v4" ]; then echo "    ip saddr { $v4 } accept"; fi
    if [ -n "$v6" ]; then echo "    ip6 saddr { $v6 } accept"; fi
    echo "    drop"
    echo "  }"
    echo "}"
  } > "$RULES_FILE.new"
}

# Sets ALLOWED, or OPEN to the reason the ports stay open.
restrict_ports() {
  ALLOWED="" OPEN=""
  addresses="${PLANE_ADDRESSES:-$(sed -n 's/^PLANE_ADDRESSES=//p' "$ADDRESS_FILE")}"
  addresses="$(echo "$addresses" | tr ',' ' ')"
  if [ -n "${PLANE_ADDRESSES:-}" ]; then
    tmp_env="$(mktemp)"
    grep -v '^PLANE_ADDRESSES=' "$ADDRESS_FILE" > "$tmp_env" || true
    echo "PLANE_ADDRESSES=${PLANE_ADDRESSES}" >> "$tmp_env"
    mv "$tmp_env" "$ADDRESS_FILE"
    chmod 600 "$ADDRESS_FILE"
  fi

  nft="$(command -v nft)" || { OPEN="nft is not installed"; return; }
  if [ -z "$addresses" ]; then
    host="${PLANE_ENDPOINT%:*}"
    host="${host#[}"
    host="${host%]}"
    addresses="$(getent ahosts "$host" | awk '{print $1}' | sort -u | tr '\n' ' ')"
    [ -n "$addresses" ] || { OPEN="$host does not resolve"; return; }
  fi

  write_rules "$addresses"
  # A refused file must not replace the one that loads at boot.
  "$nft" -f "$RULES_FILE.new" || { OPEN="nft refused $RULES_FILE.new"; return; }
  mv "$RULES_FILE.new" "$RULES_FILE"
  ALLOWED="${addresses% }"

  command -v systemctl > /dev/null 2>&1 || { OPEN="without systemd the rules are gone after a reboot"; return; }
  cat > /etc/systemd/system/tidefly-agent-firewall.service << EOF
[Unit]
Description=Tidefly Agent firewall
After=nftables.service
Before=docker.service podman-restart.service tidefly-agent.service${AGENT_UID:+ user@$AGENT_UID.service}
PartOf=nftables.service
ReloadPropagatedFrom=nftables.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=$nft -f $RULES_FILE
ExecReload=$nft -f $RULES_FILE

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable tidefly-agent-firewall > /dev/null 2>&1 \
    && systemctl restart tidefly-agent-firewall \
    || OPEN="the unit tidefly-agent-firewall does not start, the rules are gone after a reboot"
}
restrict_ports

# ── Write docker-compose.yml ──────────────────────────────────────────────────
COMPOSE_FILE="$CONFIG_DIR/docker-compose.yml"
if [ -z "$AGENT_USER" ]; then
cat > "$COMPOSE_FILE" << EOF
services:
  tidefly-agent:
    image: ${IMAGE}:${TAG}
    container_name: ${CONTAINER_NAME}
    restart: unless-stopped
    # SELinux would keep the agent from the socket of the runtime.
    security_opt:
      - label=disable
    env_file:
      - ${ENV_FILE}
    volumes:
      - ${SOCKET}:${SOCKET}
      - ${CONFIG_DIR}:${CONFIG_DIR}
    network_mode: host
EOF
success "Compose file written to $COMPOSE_FILE"
fi

# ── Pull image ────────────────────────────────────────────────────────────────
info "Pulling ${IMAGE}:${TAG}..."
asuser $RUNTIME pull "${IMAGE}:${TAG}" || error "Failed to pull image. Check your internet connection."

# ── Stop existing container if running ───────────────────────────────────────
if asuser $RUNTIME inspect "$CONTAINER_NAME" > /dev/null 2>&1; then
  info "Stopping existing $CONTAINER_NAME..."
  asuser $RUNTIME rm -f "$CONTAINER_NAME" > /dev/null
fi

# ── Start container ───────────────────────────────────────────────────────────
info "Starting tidefly-agent..."

# SELinux would keep the agent from the socket of the runtime.
if [ -n "$AGENT_USER" ]; then
  asuser $RUNTIME run -d \
    --security-opt label=disable \
    --name "$CONTAINER_NAME" \
    --restart unless-stopped \
    --env-file "$ENV_FILE" \
    -v "${SOCKET}:${SOCKET}" \
    -v "${CONFIG_DIR}:${CONFIG_DIR}" \
    --network host \
    "${IMAGE}:${TAG}"
elif command -v docker > /dev/null 2>&1 && [ "$RUNTIME" = "docker" ] && command -v docker-compose > /dev/null 2>&1; then
  docker-compose -f "$COMPOSE_FILE" up -d
elif command -v docker > /dev/null 2>&1 && [ "$RUNTIME" = "docker" ]; then
  docker compose -f "$COMPOSE_FILE" up -d 2>/dev/null || \
  $RUNTIME run -d \
    --name "$CONTAINER_NAME" \
    --restart unless-stopped \
    --env-file "$ENV_FILE" \
    -v "${SOCKET}:${SOCKET}" \
    -v "${CONFIG_DIR}:${CONFIG_DIR}" \
    --network host \
    "${IMAGE}:${TAG}"
else
  $RUNTIME run -d \
    --security-opt label=disable \
    --name "$CONTAINER_NAME" \
    --restart unless-stopped \
    --env-file "$ENV_FILE" \
    -v "${SOCKET}:${SOCKET}" \
    -v "${CONFIG_DIR}:${CONFIG_DIR}" \
    --network host \
    "${IMAGE}:${TAG}"
fi

# ── Install systemd service ───────────────────────────────────────────────────
if [ -n "$AGENT_USER" ]; then
  UNIT_DIR="$USER_HOME/.config/systemd/user"
  BIN="$(asuser sh -c 'command -v "$1"' sh "$RUNTIME")"
  asuser mkdir -p "$UNIT_DIR"
  asuser sh -c 'cat > "$1"' sh "$UNIT_DIR/tidefly-agent.service" << EOF
[Unit]
Description=Tidefly Agent
After=${RUNTIME_UNIT}
Requires=${RUNTIME_UNIT}

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=${BIN} start ${CONTAINER_NAME}
ExecStop=${BIN} stop ${CONTAINER_NAME}

[Install]
WantedBy=default.target
EOF
  asuser systemctl --user daemon-reload
  asuser systemctl --user enable tidefly-agent.service > /dev/null 2>&1
  success "Systemd service of $AGENT_USER installed — agent will start on boot"
elif command -v systemctl > /dev/null 2>&1; then
  cat > /etc/systemd/system/tidefly-agent.service << EOF
[Unit]
Description=Tidefly Agent
After=network-online.target ${RUNTIME}.service
Wants=network-online.target

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=${RUNTIME} start ${CONTAINER_NAME}
ExecStop=${RUNTIME} stop ${CONTAINER_NAME}

[Install]
WantedBy=multi-user.target
EOF
  systemctl daemon-reload
  systemctl enable tidefly-agent > /dev/null 2>&1
  success "Systemd service installed — agent will start on boot"
fi

# ── Done ──────────────────────────────────────────────────────────────────────
echo ""
success "tidefly-agent ${TAG} installed and running!"
echo ""
info "Useful commands${AGENT_USER:+, as $AGENT_USER}:"
info "  Logs:    ${RUNTIME} logs -f ${CONTAINER_NAME}"
info "  Status:  ${RUNTIME} inspect ${CONTAINER_NAME}"
info "  Stop:    ${RUNTIME} stop ${CONTAINER_NAME}"
info "  Config:  ${ENV_FILE}"
echo ""
info "The agent will register with your Plane automatically."
info "Once registered, it will appear in the Tidefly UI → Servers."
echo ""
if [ -n "$ALLOWED" ]; then
  success "Ports $WORKER_PORTS accept connections from $ALLOWED only"
fi
if [ -n "$OPEN" ]; then
  if [ -n "$ALLOWED" ]; then
    warn "This does not last: $OPEN."
  else
    warn "Ports $WORKER_PORTS are not protected: $OPEN."
  fi
  warn "Restrict them yourself, see docs/operations.md."
fi
}
