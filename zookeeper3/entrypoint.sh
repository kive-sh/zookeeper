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

# Existing clusters stored txnlogs in dataDir. ZK 3.8+ refuses to start when
# dataLogDir is split and dataDir/version-2 still contains log.* files.
# Host ./logs is rsync-protected (same as ./data); ./datalog is not.
mkdir -p /logs/version-2
shopt -s nullglob
for src in /data/version-2 /datalog/version-2 /data/datalog/version-2; do
  files=("${src}"/log.*)
  if ((${#files[@]})) && [ -e "${files[0]}" ]; then
    echo "migrating ${#files[@]} txnlog file(s) from ${src} to /logs/version-2" >&2
    mv -- "${files[@]}" /logs/version-2/
  fi
done

# zoo.cfg is a read-only mount. Reconfig writes a versioned membership file
# (zoo.cfg.dynamic.<zxid>) and points the data-dir zoo.cfg at it. A later
# start rebuilds that zoo.cfg, so keep the pointer. Resetting it to the
# first-boot zoo.cfg.dynamic drops every server that joined after bootstrap.
dynamic=/data/zoo.cfg.dynamic
if [ -f /data/zoo.cfg ]; then
  pointed=$(awk -F= '/^dynamicConfigFile=/{print $2; exit}' /data/zoo.cfg)
  if [ -n "$pointed" ] && [ -s "$pointed" ]; then
    dynamic=$pointed
  fi
fi
if [ "$dynamic" = /data/zoo.cfg.dynamic ] && [ ! -s /data/zoo.cfg.dynamic ]; then
  grep -E '^server\.[0-9]+=' /conf/zoo.cfg > /data/zoo.cfg.dynamic
  if [ ! -s /data/zoo.cfg.dynamic ]; then
    echo "zoo.cfg has no server.N lines" >&2
    exit 1
  fi
fi
grep -v -E '^server\.[0-9]+=' /conf/zoo.cfg | grep -v -E '^dynamicConfigFile=' > /data/zoo.cfg
printf 'dynamicConfigFile=%s\n' "$dynamic" >> /data/zoo.cfg
ln -sfn /conf/logback.xml /data/logback.xml
export ZOOCFGDIR=/data

exec /docker-entrypoint.sh zkServer.sh start-foreground
