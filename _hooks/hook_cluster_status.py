#!/usr/bin/env python3
"""Print ZooKeeper ensemble leader and followers."""

from __future__ import annotations

import sys

import kive
import zookeeper_lib as zk


def main() -> int:
    if not kive.is_one_shot():
        return 0

    port = zk.client_port()
    workers = zk.zookeeper_workers()
    if not workers:
        sys.stderr.write(f"no workers in kive/job/{zk.job()}\n")
        return 1

    leader = None
    replicas: list[tuple[str, str]] = []
    queried = None

    for host in workers:
        fields = zk.fetch_node_stat(host, port)
        if fields is None:
            replicas.append(("unreachable", zk.node_endpoint(host, workers, port)))
            continue
        if queried is None:
            queried = host
        mode = (fields.get("Mode") or "").lower()
        line = zk.node_endpoint(host, workers, port, fields)
        if mode == "leader":
            leader = line
        else:
            replicas.append((mode or "unknown", line))

    if queried is None:
        sys.stderr.write(f"failed to fetch stat from {zk.job()} nodes\n")
        return 1

    pg_job = zk.postgres_job()
    print(f"ensemble: {len(workers)} nodes", flush=True)
    print(f"postgres_job: {pg_job} (DCS /service/{pg_job})", flush=True)
    print(f"queried: {queried}:{port}", flush=True)
    print(f"master: {leader or 'none'}", flush=True)
    if replicas:
        print("replicas:", flush=True)
        for role, line in replicas:
            print(f"  - [{role}] {line}", flush=True)
    else:
        print("replicas: none", flush=True)

    return 0


if __name__ == "__main__":
    raise SystemExit(main())
