#!/usr/bin/env python3
"""pre_deploy and cli: rollout order for first deploy vs rolling upgrade.

  - First deploy (ensemble unreachable): server.1 first so quorum can form.
  - Rolling upgrade (ensemble running): followers first, ZooKeeper leader last.

Fails closed: ordering errors block deploy instead of silently using defaults.
"""

from __future__ import annotations

import sys

import kive
import zookeeper_lib as zk


def plan() -> None:
    workers = zk.assert_layout()
    if not workers:
        raise RuntimeError(f"no workers in kive/job/{zk.job()}")
    if kive.allocation_ip() != zk.leader_ip():
        return

    if zk.standalone():
        zk.log(f"rollout_order: standalone -> {workers}")
        kive.put_rollout_order(workers).raise_for_status()
        return

    leader = zk.active_leader_ip(workers) if zk.is_cluster_running(workers) else None

    if leader and leader in workers:
        order = [ip for ip in workers if ip != leader] + [leader]
        zk.log(f"rollout_order: rolling upgrade, leader {leader} last -> {order}")
    else:
        bootstrap = zk.leader_ip()
        order = [bootstrap] + [ip for ip in workers if ip != bootstrap]
        zk.log(f"rollout_order: first deploy, {bootstrap} first -> {order}")

    kive.put_rollout_order(order).raise_for_status()


def main() -> int:
    try:
        plan()
    except Exception as exc:  # noqa: BLE001
        sys.stderr.write(f"{zk.job()} rollout_order failed: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
