# Zookeeper JVM memory high

## Alert

- `zookeeper jvm memory high` — heap above 85%

## Diagnosis

```bash
docker logs "$(docker ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" --tail 50 | grep -i gc
curl -s http://127.0.0.1:<zookeeper_port_metrics>/metrics | grep jvm_memory
```

Heap size comes from the kive job reservation `$M` (`kive/job/zookeeper/memory`):
roughly `min(0.75×$M, $M−256 MB)`, floored, with a 256 MB floor — leave room for
native/metaspace inside the container `mem_limit`.

## Remediation

1. Raise `[zookeeper] memory` in `bucket.jobs.conf` (then `kive build && kive deploy --jobs zookeeper`) so both `mem_limit` and `-Xmx` re-render
2. Reduce znode/watch growth or client session churn
3. Restart during a maintenance window if heap is exhausted
