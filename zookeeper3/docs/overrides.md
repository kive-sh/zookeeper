# Variable overrides

Defaults in `vars.conf`; overrides in `workspace/bucket.jobs.conf`. Bucket block wins.

```mermaid
flowchart LR
  varsConf["vars.conf"] --> build["kive build"]
  bucketJobs["bucket.jobs.conf"] --> build
  build --> kv["KV"]
  kv --> deploy["kive deploy"]
```

```text
job zookeeper {
  memory("4 gb");
  cpu("4800 mhz");
  role("leader");
}
```

After edits: `kive build && kive deploy --jobs zookeeper`.

## Keys

| Key | Default | Constraint | Effect |
|-----|---------|------------|--------|
| `memory` | — | manifest min/max | Cgroup limit `$M` |
| `cpu` | — | manifest min/max | CPU request millicores |
| `role` | `leader` | — | Ensemble role name in templates |
| (workers) | — | 1, 3, or 5 allocations | `constraints.workers` |

## Bucket-wide

| Key | In `bucket.conf` |
|-----|------------------|
| `image_registry` | Image pull prefix |
| `metrics_acl_extra_ips` | Scrape ACL for `<job>_port_metrics` |
| `vm_overcommit_memory` / `vm_overcommit_ratio` | Host profile for dedicated vs shared VMs |