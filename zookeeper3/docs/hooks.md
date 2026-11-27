# Hooks

WASM hooks run on the CLI host (`_hooks/hook.wasm`). Public zips omit `hook_test_*` blocks.

## When hooks run

| `executed_on` | Trigger |
|---------------|---------|
| `cli` | `kive hooks <name> <job>` |
| `pre_deploy` / `post_deploy` | `kive deploy` |
| `readiness` | `kive health_check` after probes |

## Hooks

### `hook_plan_order` — `pre_deploy`, `cli`

Fail-closed rollout order (bootstrap vs rolling). No upstream job demand.

```bash
kive hooks hook_plan_order zookeeper
```

### `hook_health_check` — `readiness`

Ensemble majority and one leader (skipped on single-node).

### `hook_replace_node` — `cli`, `pre_deploy`, `post_deploy`

CLI sets `replace_node=requested`. Next deploy reconfigures one follower.

```bash
kive hooks hook_replace_node zookeeper
kive deploy --jobs zookeeper
```

### `hook_cluster_status` — `cli`

Leader and followers via 4lw `srvr`.

```bash
kive hooks hook_cluster_status zookeeper
```