# Zookeeper data growth

## Alerts

- `zookeeper znode count high` — above 1M znodes
- `zookeeper data size high` — above 1 GB approximate data
- `zookeeper watch count high` — above 10k watches

## Diagnosis

```bash
docker exec "$(docker ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" zkCli.sh -server 127.0.0.1:<zookeeper_port_client> ls /
docker exec "$(docker ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" zkCli.sh -server 127.0.0.1:<zookeeper_port_client> stat
```

Inspect Patroni DCS path (`postgres_job` from `[zookeeper]` in `bucket.jobs.conf`,
default `postgres16`):

```bash
docker exec "$(docker ps --format '{{.Names}}' | grep -E '[0-9a-z]+-zookeeper$' | head -1)" zkCli.sh -server 127.0.0.1:<zookeeper_port_client> ls /service/postgres16
```

## Remediation

1. Purge stale znodes from misconfigured clients
2. Review Patroni history nodes and old session ephemerals
3. Plan ensemble expansion or snapshot tuning if growth is legitimate
