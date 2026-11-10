#!/bin/sh
# One-node ZooKeeper. Generates state/certs, then starts Compose.
set -eu
cd "$(dirname "$0")"
here=$(pwd)
state=$here/state

own() {
  mkdir -p "$@"
  if chown -R 1000:1000 "$@" 2>/dev/null; then
    return 0
  fi
  chmod -R a+rwX "$@"
}

docker_bridge() {
  command -v docker >/dev/null 2>&1 || return 1
  docker compose version >/dev/null 2>&1 || return 1
  probe=kive-dev-probe-$$
  docker network create "$probe" >/dev/null 2>&1 || return 1
  docker network rm "$probe" >/dev/null 2>&1 || true
}

compose() {
  if docker_bridge; then
    docker compose -f "$here/docker-compose.yml" "$@"
  elif command -v podman >/dev/null 2>&1; then
    sock="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}/podman/podman.sock"
    if [ ! -S "$sock" ]; then
      systemctl --user start podman.socket >/dev/null 2>&1 || true
    fi
    PODMAN_COMPOSE_WARNING_LOGS=false podman compose -f "$here/docker-compose.yml" -f "$here/docker-compose.podman.yml" "$@"
  else
    echo "docker compose or podman compose is required" >&2
    exit 1
  fi
}

own "$state/certs" "$state/data/data" "$state/data/logs" "$state/logs"
python3 "$here/mkcerts.py" "$state/certs" quorum,zookeeper3,pkcs8,pem
# The process is uid 1000 and reads quorum.pem. Fall back when chown is not allowed.
chown -R 1000:1000 "$state/certs" 2>/dev/null || chmod -R a+rX "$state/certs"
compose up "$@"
