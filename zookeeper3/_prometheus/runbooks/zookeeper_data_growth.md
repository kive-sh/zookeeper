# Zookeeper data growth

## Alerts

- `zookeeper znode count high` — above 1M znodes
- `zookeeper data size high` — above 1 GB approximate data
- `zookeeper watch count high` — above 10k watches

## Diagnosis

```bash
podman exec "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" zkCli.sh -server 127.0.0.1:<zookeeper_port_client> ls /
podman exec "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" zkCli.sh -server 127.0.0.1:<zookeeper_port_client> stat
```

Inspect Patroni DCS path (`/service/<postgres-job>`; scope is the Patroni job name):

```bash
podman exec "$(podman ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" zkCli.sh -server 127.0.0.1:<zookeeper_port_client> ls /service/postgres16
```

## Remediation

1. Purge stale znodes from misconfigured clients
2. Review Patroni history nodes and old session ephemerals
3. Plan ensemble expansion or snapshot tuning if growth is legitimate
