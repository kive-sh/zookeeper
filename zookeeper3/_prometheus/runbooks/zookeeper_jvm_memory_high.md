# Zookeeper JVM memory high

## Alert

- `zookeeper jvm memory high` — heap above 85%

## Diagnosis

```bash
podman logs "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" --tail 50 | grep -i gc
curl -s http://127.0.0.1:<zookeeper_port_metrics>/metrics | grep jvm_memory
```

Heap size comes from the RAM available to ZooKeeper `$M` (`kive/job/zookeeper/memory`):
`max(256, min(⌊$M/2⌋, 4096))` MB — 50% of `$M`, cap 4 GB. The other half of the
cgroup is for Netty/direct/native. `$M` is not whole VM RAM (OS/coroot are already excluded).

## Remediation

1. Raise `[zookeeper] memory` in `bucket.jobs.conf` (then `kive build && kive deploy --jobs zookeeper`) so both the pod memory limit and `-Xmx` re-render
2. Reduce znode/watch growth or client session churn
3. Restart during a maintenance window if heap is exhausted
