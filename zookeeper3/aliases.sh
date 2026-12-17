# Source this in a container shell. It is not read by zkServer.
#   . /conf/aliases.sh
#   connect
#
# connect opens zkCli against this node's TLS client port.
# Prefer running connect directly (mounted at /usr/local/bin/connect).

if [ -n "${KIVE_ZK_ALIASES:-}" ]; then
  return 0 2>/dev/null || exit 0
fi
KIVE_ZK_ALIASES=1

connect() {
  command connect "$@"
}