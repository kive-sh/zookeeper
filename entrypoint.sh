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

exec /docker-entrypoint.sh zkServer.sh start-foreground
