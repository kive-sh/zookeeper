#!/usr/bin/env bash
set -euo pipefail

# kive stages quorum.crt/key + ca-trust.crt under ./certs (mounted at /conf/certs).
# ZooKeeper PEM keystore needs cert+key in one file; Makefile builds quorum.pem
# next to those leaves before start.
if [ ! -f /conf/certs/quorum.pem ]; then
  echo "missing /conf/certs/quorum.pem (run make fix-certs-perms)" >&2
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

# zoo.cfg is a read-only mount. Reconfig writes membership to the data
# directory. Later starts keep that file so a server.N-only zoo.cfg rewrite
# does not roll the ensemble back.
if [ ! -s /data/zoo.cfg.dynamic ]; then
  grep -E '^server\.[0-9]+=' /conf/zoo.cfg > /data/zoo.cfg.dynamic
  if [ ! -s /data/zoo.cfg.dynamic ]; then
    echo "zoo.cfg has no server.N lines" >&2
    exit 1
  fi
fi
grep -v -E '^server\.[0-9]+=' /conf/zoo.cfg | grep -v -E '^dynamicConfigFile=' > /data/zoo.cfg
printf 'dynamicConfigFile=/data/zoo.cfg.dynamic\n' >> /data/zoo.cfg
ln -sfn /conf/logback.xml /data/logback.xml
export ZOOCFGDIR=/data

exec /docker-entrypoint.sh zkServer.sh start-foreground
