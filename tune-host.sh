#!/usr/bin/env bash
# Idempotent host OS tuning for kive ZooKeeper workers.
# vm.overcommit_memory is host-wide; set vars/bucket vm_overcommit_memory in
# workspace/bucket.conf (default 2). Use 0 on shared test/accept VMs.
# Does not reserve static hugepages (JVM heap is sized from kive memory reservation).
set -euo pipefail

SYSCTL_DROPIN="/etc/sysctl.d/99-kive-zookeeper.conf"
LIMITS_DROPIN="/etc/security/limits.d/99-kive-zookeeper.conf"
THP_SCRIPT="/usr/local/lib/kive/zookeeper-thp.sh"
THP_SERVICE="/etc/systemd/system/kive-zookeeper-thp.service"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ENV_FILE="${SCRIPT_DIR}/tune-host.env"

if [ "$(id -u)" -ne 0 ]; then
  echo "tune-host.sh: must run as root (make start uses sudo on kive workers)" >&2
  exit 1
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

apply_thp() {
  local base enabled defrag
  for base in /sys/kernel/mm/transparent_hugepage /sys/kernel/mm/redhat_transparent_hugepage; do
    enabled="${base}/enabled"
    defrag="${base}/defrag"
    if [ -w "${enabled}" ]; then
      echo never > "${enabled}" || true
      echo "tune-host: THP enabled=$(cat "${enabled}" 2>/dev/null || true)"
    fi
    if [ -w "${defrag}" ]; then
      echo never > "${defrag}" || true
      echo "tune-host: THP defrag=$(cat "${defrag}" 2>/dev/null || true)"
    fi
  done
}

install_thp_persistence() {
  mkdir -p "$(dirname "${THP_SCRIPT}")"
  cat > "${THP_SCRIPT}" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
for base in /sys/kernel/mm/transparent_hugepage /sys/kernel/mm/redhat_transparent_hugepage; do
  [ -w "${base}/enabled" ] && echo never > "${base}/enabled" || true
  [ -w "${base}/defrag" ] && echo never > "${base}/defrag" || true
done
EOF
  chmod 0755 "${THP_SCRIPT}"

  if command -v systemctl >/dev/null 2>&1 && [ -d /etc/systemd/system ]; then
    cat > "${THP_SERVICE}" <<EOF
[Unit]
Description=Disable Transparent Huge Pages for kive ZooKeeper
After=local-fs.target
DefaultDependencies=no

[Service]
Type=oneshot
ExecStart=${THP_SCRIPT}
RemainAfterExit=yes

[Install]
WantedBy=multi-user.target
EOF
    systemctl daemon-reload >/dev/null 2>&1 || true
    systemctl enable --now kive-zookeeper-thp.service >/dev/null 2>&1 || true
    echo "tune-host: installed systemd oneshot kive-zookeeper-thp.service"
  else
    echo "tune-host: no systemd; THP will be reapplied on each make start"
  fi
}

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

apply_thp
install_thp_persistence

echo "tune-host: done (swappiness=$(sysctl -n vm.swappiness 2>/dev/null || echo '?') overcommit=$(sysctl -n vm.overcommit_memory 2>/dev/null || echo '?') configured=${OVERCOMMIT_MEMORY}/${OVERCOMMIT_RATIO})"
