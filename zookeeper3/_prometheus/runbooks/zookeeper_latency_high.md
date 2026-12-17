# Zookeeper latency / disk slow

## Alerts

- `zookeeper avg latency high` — `avg_latency > 100` ms
- `zookeeper fsync slow` — high fsync time rate
- `zookeeper snapshot slow` — high snapshot time rate

## Diagnosis

```bash
podman exec "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" zkCli.sh -server 127.0.0.1:<zookeeper_port_client> stat
podman logs "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" --tail 100
iostat -x 1 5
df -h
```

## Remediation

1. Check disk latency and free space on `./data`
2. Reduce client load or batch writes to ZK
3. Tune `tickTime`, `syncLimit`, and JVM heap (`SERVER_JVMFLAGS` in kube.yml) if sustained under load
