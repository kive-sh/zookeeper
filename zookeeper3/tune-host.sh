#!/usr/bin/env bash
# Idempotent host OS tuning for kive ZooKeeper workers.
# vm.overcommit_memory is host-wide; set vars/bucket vm_overcommit_memory in
# workspace/bucket.conf (default 2). Use 0 on shared test/accept VMs.
# THP=never is applied by the Quadlet unit ExecStartPre (runs on boot too).
# Does not reserve static hugepages (JVM heap is sized from kive memory reservation).
set -euo pipefail

SYSCTL_DROPIN="/etc/sysctl.d/99-kive-zookeeper.conf"
LIMITS_DROPIN="/etc/security/limits.d/99-kive-zookeeper.conf"
LEGACY_THP_SCRIPT="/usr/local/lib/kive/zookeeper-thp.sh"
LEGACY_THP_SERVICE="/etc/systemd/system/kive-zookeeper-thp.service"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ENV_FILE="${SCRIPT_DIR}/tune-host.env"

if [ "$(id -u)" -ne 0 ]; then
  echo "tune-host.sh: host sysctl and limits skipped (rootless Podman, no passwordless sudo); apply them on the host before start" >&2
  exit 0
fi

if [ -f "${ENV_FILE}" ]; then
  # shellcheck disable=SC1090
  . "${ENV_FILE}"
fi
OVERCOMMIT_MEMORY="${VM_OVERCOMMIT_MEMORY:-2}"
OVERCOMMIT_RATIO="${VM_OVERCOMMIT_RATIO:-80}"
case "${OVERCOMMIT_MEMORY}" in
  0|1|2) ;;
  *)
    echo "tune-host.sh: invalid VM_OVERCOMMIT_MEMORY='${OVERCOMMIT_MEMORY}' (want 0, 1, or 2)" >&2
    exit 1
    ;;
esac
case "${OVERCOMMIT_RATIO}" in
  ''|*[!0-9]*)
    echo "tune-host.sh: invalid VM_OVERCOMMIT_RATIO='${OVERCOMMIT_RATIO}' (want a positive integer)" >&2
    exit 1
    ;;
esac
if [ "${OVERCOMMIT_RATIO}" -lt 1 ]; then
  echo "tune-host.sh: invalid VM_OVERCOMMIT_RATIO='${OVERCOMMIT_RATIO}' (want a positive integer)" >&2
  exit 1
fi

# Previous deploys enabled a host-wide oneshot. Drop it; do not rmdir
# /usr/local/lib/kive (postgres may still own files there).
if command -v systemctl >/dev/null 2>&1; then
  systemctl disable --now kive-zookeeper-thp.service >/dev/null 2>&1 || true
fi
rm -f "${LEGACY_THP_SERVICE}" \
  /etc/systemd/system/multi-user.target.wants/kive-zookeeper-thp.service \
  "${LEGACY_THP_SCRIPT}"
if command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; then
  systemctl daemon-reload >/dev/null 2>&1 || true
fi

cat > "${SYSCTL_DROPIN}" <<EOF
# kive zookeeper — worker VM/FS tuning
# overcommit_memory=${OVERCOMMIT_MEMORY} from vars/bucket (host-wide).
vm.swappiness = 1
vm.dirty_background_ratio = 5
vm.dirty_ratio = 20
vm.zone_reclaim_mode = 0
vm.overcommit_memory = ${OVERCOMMIT_MEMORY}
vm.overcommit_ratio = ${OVERCOMMIT_RATIO}
fs.file-max = 2097152
fs.aio-max-nr = 1048576
net.core.somaxconn = 4096
net.ipv4.tcp_max_syn_backlog = 4096
# tcp_retries2=5 drops a dead quorum peer in tens of seconds so failover is
# not stuck behind the Linux default (~15 min). It is host-wide and can also
# reset a slow but live connection under loss or high latency. Intentional.
net.ipv4.tcp_retries2 = 5
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_keepalive_time = 60
net.ipv4.tcp_keepalive_intvl = 10
net.ipv4.tcp_keepalive_probes = 6
EOF

if sysctl --system >/dev/null 2>&1; then
  echo "tune-host: applied ${SYSCTL_DROPIN} via sysctl --system"
elif sysctl -p "${SYSCTL_DROPIN}" >/dev/null 2>&1; then
  echo "tune-host: applied ${SYSCTL_DROPIN} via sysctl -p"
else
  echo "tune-host: warning: wrote ${SYSCTL_DROPIN} but could not reload sysctl" >&2
fi

cat > "${LIMITS_DROPIN}" <<'EOF'
# kive zookeeper — raise process FD/nproc ceilings (maxClientCnxns + quorum)
* soft nofile 65536
* hard nofile 65536
* soft nproc 65536
* hard nproc 65536
EOF
echo "tune-host: wrote ${LIMITS_DROPIN}"

echo "tune-host: done (swappiness=$(sysctl -n vm.swappiness 2>/dev/null || echo '?') overcommit=$(sysctl -n vm.overcommit_memory 2>/dev/null || echo '?') configured=${OVERCOMMIT_MEMORY}/${OVERCOMMIT_RATIO})"
