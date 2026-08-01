#!/bin/sh
set -eu

test -d /opt/java/openjdk
test -d /apache-zookeeper-3.9.5-bin
test -x /docker-entrypoint.sh
test -d /data
test -d /datalog
test -d /logs
test -d /conf

exec /docker-entrypoint.sh "$@"
