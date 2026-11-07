#!/usr/bin/env bash
set -euo pipefail

# kive stages quorum.crt, quorum.key, quorum.pem, and ca-trust.crt under
# ./certs (mounted at /conf/certs). ZooKeeper reads quorum.pem.
if [ ! -f /conf/certs/quorum.pem ]; then
  echo "missing /conf/certs/quorum.pem" >&2
  exit 1
fi

if [ ! -f /conf/certs/ca-trust.crt ]; then
  echo "missing /conf/certs/ca-trust.crt" >&2
  exit 1
fi

# Snapshots live in /data/data. Transaction logs live in /data/logs.
# Older builds wrote both under /data, or txn logs under /logs or /datalog.
# Leave the operational log and the start stamp in /logs.
# This process is uid 1000 and cannot chown a root-owned directory.
# make start owns ./data/data and ./data/logs before the container runs.
mkdir -p /data/data/version-2 /data/logs/version-2
shopt -s nullglob
for src in /logs/version-2 /datalog/version-2 /data/version-2 /data/datalog/version-2; do
  files=("${src}"/log.*)
  if ((${#files[@]})) && [ -e "${files[0]}" ]; then
    echo "migrating ${#files[@]} txnlog file(s) from ${src} to /data/logs/version-2" >&2
    mv -- "${files[@]}" /data/logs/version-2/
  fi
done
snaps=(/data/version-2/snapshot.*)
if ((${#snaps[@]})) && [ -e "${snaps[0]}" ]; then
  echo "migrating ${#snaps[@]} snapshot file(s) from /data/version-2 to /data/data/version-2" >&2
  mv -- "${snaps[@]}" /data/data/version-2/
fi
if [ -f /data/myid ] && [ ! -e /data/data/myid ]; then
  echo "migrating /data/myid to /data/data/myid" >&2
  mv -- /data/myid /data/data/myid
fi

# zoo.cfg is a read-only mount. Reconfig writes a versioned membership file
# (zoo.cfg.dynamic.<zxid>) and points the data-dir zoo.cfg at it. A later
# start rebuilds that zoo.cfg, so keep the pointer. Resetting it to the
# first-boot zoo.cfg.dynamic drops every server that joined after bootstrap.
#
# A pointer that is already set is authoritative. If its target is missing or
# empty, refuse to start. Do not fall back to the bootstrap membership.
dynamic=""
if [ -f /data/zoo.cfg ]; then
  pointed=$(awk -F= '/^dynamicConfigFile=/{print $2; exit}' /data/zoo.cfg)
  if [ -n "$pointed" ]; then
    if [ ! -s "$pointed" ]; then
      echo "refusing to start: dynamicConfigFile=${pointed} is missing or empty; will not reset membership to the bootstrap zoo.cfg.dynamic" >&2
      exit 1
    fi
    dynamic=$pointed
  fi
fi
if [ -z "$dynamic" ]; then
  dynamic=/data/zoo.cfg.dynamic
  if [ ! -s /data/zoo.cfg.dynamic ]; then
    grep -E '^server\.[0-9]+=' /conf/zoo.cfg > /data/zoo.cfg.dynamic
    if [ ! -s /data/zoo.cfg.dynamic ]; then
      echo "zoo.cfg has no server.N lines" >&2
      exit 1
    fi
  fi
fi
grep -v -E '^server\.[0-9]+=' /conf/zoo.cfg | grep -v -E '^dynamicConfigFile=' > /data/zoo.cfg
printf 'dynamicConfigFile=%s\n' "$dynamic" >> /data/zoo.cfg
ln -sfn /conf/logback.xml /data/logback.xml
export ZOOCFGDIR=/data

exec /docker-entrypoint.sh zkServer.sh start-foreground
