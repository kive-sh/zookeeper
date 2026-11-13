# Source this in a container shell. It is not read by zkServer.
#   . /conf/aliases.sh
#   connect
#
# connect opens zkCli against this node's TLS client port.

if [ -n "${KIVE_ZK_ALIASES:-}" ]; then
  return 0 2>/dev/null || exit 0
fi
KIVE_ZK_ALIASES=1

_client_port() {
  local port
  port=$(sed -n 's/^clientPort=//p' /conf/zoo.cfg 2>/dev/null | head -1)
  if [ -z "$port" ]; then
    echo "aliases.sh: clientPort missing in /conf/zoo.cfg" >&2
    return 1
  fi
  echo "$port"
}

_tls_client_jvmflags() {
  printf '%s' \
    "-Dzookeeper.clientCnxnSocket=org.apache.zookeeper.ClientCnxnSocketNetty" \
    " -Dzookeeper.client.secure=true" \
    " -Dzookeeper.ssl.keyStore.location=/conf/certs/quorum.pem" \
    " -Dzookeeper.ssl.keyStore.type=PEM" \
    " -Dzookeeper.ssl.trustStore.location=/conf/certs/ca-trust.crt" \
    " -Dzookeeper.ssl.trustStore.type=PEM" \
    " -Dzookeeper.ssl.hostnameVerification=false"
}

connect() {
  local port flags
  port=$(_client_port) || return 1
  flags=$(_tls_client_jvmflags)
  export CLIENT_JVMFLAGS="$flags"
  exec zkCli.sh -server "127.0.0.1:${port}" "$@"
}
