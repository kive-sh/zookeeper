#!/usr/bin/env python3
"""health_check: require local Mode and ensemble majority on every node.

TCP/HTTP probes confirm ports are open. This hook uses TLS four-letter `srvr`
so Mode is real ensemble state, not just a listening socket. Readiness passes
only after cluster formation (majority with Mode + one leader for n>1).
"""

from __future__ import annotations

import sys

import kive
import zookeeper_lib as zk


def main() -> int:
    worker_ip = kive.allocation_ip()
    try:
        mode = zk.assert_local_node_healthy()
        zk.log(f"{worker_ip}: mode={mode}")

        ready, leader = zk.assert_ensemble_majority()
        zk.log(
            f"ensemble majority ok ({ready} nodes, leader={leader or '?'})"
        )
    except Exception as exc:  # noqa: BLE001 - surface as health failure
        sys.stderr.write(f"{zk.job()} health check failed on {worker_ip}: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
