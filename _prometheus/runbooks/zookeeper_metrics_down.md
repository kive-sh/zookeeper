# Zookeeper metrics down

## Alert

- `zookeeper metrics down` — `/metrics` scrape failing for 5 minutes

## Diagnosis

```bash
kive job_command zookeeper command_cluster_status
podman ps --filter name=zookeeper
podman logs "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" --tail 50
curl -s http://127.0.0.1:<zookeeper_port_metrics>/metrics | head
```

## Remediation

1. Restart the node: `make -C jobs/zookeeper restart`
2. Check `zoo.cfg` and `./data` permissions
3. Verify the metrics port in `kive cat kv get kive/bucket zookeeper_port_metrics`
