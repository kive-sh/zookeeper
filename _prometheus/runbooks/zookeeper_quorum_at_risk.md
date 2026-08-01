# Zookeeper quorum at risk

## Alert

- `zookeeper quorum at risk` — fewer than a majority of scrape targets are `up`
  (`count(up==1) < floor(count(up)/2)+1`; for 3 nodes that is `< 2`)

## Diagnosis

```bash
kive hooks hook_cluster_status zookeeper
```

Check each ensemble member (metrics are HTTP; client port is TLS-only):

```bash
for ip in $(kive cat kv get kive/job/zookeeper workers | tr ',' ' '); do
  echo "=== $ip ==="
  curl -s --connect-timeout 2 "http://$ip:$(kive cat kv get kive/bucket zookeeper_port_metrics)/metrics" | head -1 || echo unreachable
done
```

## Remediation

1. Restore failed nodes first (deploy order: bootstrap node, then peers)
2. Do not restart more than one node at a time unless quorum is confirmed healthy
3. If data is corrupt on one node, remove its data dir and rejoin per ZooKeeper reinit docs
