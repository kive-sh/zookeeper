// Copyright 2025 Kiruba Sankar Swaminathan. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

/**
 * ZooKeeper node detail — per-node latency, fsync/snapshot, connections, heap, znodes, data.
 * Route instance: #/buckets/:id/logs/monitoring/:job/node_detail/:instance
 */

import {
  ELECTION_WINDOW,
  RATE_WINDOW,
  ZK_COLORS,
  ZK_JOB,
  formatBytes,
  instanceSel,
  kind,
  pickThemeColors,
  roleExpr,
  stripPort,
} from "./metrics.js";

export const meta = { title: "Node detail", kind: "detail" };

function first(rows) {
  if (!rows?.length) return null;
  const n = parseFloat(rows[0].value[1]);
  return isFinite(n) ? n : null;
}

export default async function render(ctx) {
  const { job = ZK_JOB, instance, prom, kit, href } = ctx;
  const { buildDashboard, formatCount, formatLatencyMs, formatPercent } = kit;

  const listHref = href.plugin(job, "ensemble");

  if (!instance) {
    ctx.fail("Missing instance", "Open a node from the Ensemble list.", {
      backHref: listHref,
      backLabel: "Ensemble",
    });
    return;
  }

  if (
    !(await ctx.requirePrometheus({
      retry: () => render(ctx),
      backHref: listHref,
      backLabel: "Ensemble",
      errorTitle: "Could not load node",
    }))
  ) {
    return;
  }

  const sel = () => instanceSel(instance, job);
  const colors = () => pickThemeColors(ZK_COLORS.detail);
  const host = stripPort(instance);

  await buildDashboard(ctx, {
    page: {
      title: host,
      titleClass: "mono",
      titleId: "obsZkNodeTitle",
      titleAside: true,
      rootClass: "obs-detail",
      headClass: "obs-detail-head",
      crumbs: [
        { label: "Monitoring", href: href.monitoring },
        { label: "Ensemble", href: listHref },
      ],
    },
    summary: { id: "nodeSummary", loading: instance },
    stats: [
      { id: "statRole", label: "Role" },
      { id: "statLatency", label: "Avg latency" },
      { id: "statConn", label: "Connections" },
      { id: "statHeap", label: "JVM heap" },
      { id: "statZnodes", label: "Znodes" },
    ],
    timeBar: { initial: "1h" },
    sections: [
      {
        id: "latency",
        title: "Latency",
        cols: 2,
        charts: [
          {
            id: "latencyGraph",
            title: "Avg latency",
            expr: () => kind(`zookeeper_avg_latency{${sel()}}`, "latency"),
            labelKey: "kind",
            keys: ["latency"],
            plotType: "line",
            format: "latency",
            colors,
          },
          {
            id: "ioGraph",
            title: "Fsync / snapshot rate",
            expr: () =>
              `(${kind(`rate(zookeeper_fsynctime_sum{${sel()}}[${RATE_WINDOW}])`, "fsync")} or ${kind(`rate(zookeeper_snapshottime_sum{${sel()}}[${RATE_WINDOW}])`, "snapshot")})`,
            labelKey: "kind",
            keys: ["fsync", "snapshot"],
            plotType: "line",
            includeZero: true,
            format: "count",
            colors,
          },
        ],
      },
      {
        id: "connections",
        title: "Connections & memory",
        cols: 2,
        charts: [
          {
            id: "connGraph",
            title: "Connections & open FDs",
            expr: () =>
              `(${kind(`zookeeper_num_alive_connections{${sel()}}`, "connections")} or ${kind(`zookeeper_open_file_descriptor_count{${sel()}}`, "open_fds")})`,
            labelKey: "kind",
            keys: ["connections", "open_fds"],
            plotType: "line",
            includeZero: true,
            format: "count",
            colors,
          },
          {
            id: "heapGraph",
            title: "JVM heap",
            expr: () =>
              kind(
                `zookeeper_jvm_memory_bytes_used{${sel()}} / zookeeper_jvm_memory_bytes_max{${sel()},area="heap"} * 100`,
                "heap"
              ),
            labelKey: "kind",
            keys: ["heap"],
            plotType: "line",
            includeZero: true,
            format: "percent",
            colors,
          },
        ],
      },
      {
        id: "data",
        title: "Data & growth",
        cols: 2,
        charts: [
          {
            id: "dataGraph",
            title: "Znodes & watches",
            expr: () =>
              `(${kind(`zookeeper_znode_count{${sel()}}`, "znodes")} or ${kind(`zookeeper_watch_count{${sel()}}`, "watches")})`,
            labelKey: "kind",
            keys: ["znodes", "watches"],
            plotType: "line",
            includeZero: true,
            format: "count",
            colors,
          },
          {
            id: "sizeGraph",
            title: "Data size & elections",
            expr: () =>
              `(${kind(`zookeeper_approximate_data_size{${sel()}}`, "data_size")} or ${kind(`increase(zookeeper_election_time_count{${sel()}}[${ELECTION_WINDOW}])`, "elections")})`,
            labelKey: "kind",
            keys: ["data_size", "elections"],
            plotType: "line",
            includeZero: true,
            yFormat: (v) => (isFinite(v) && v > 1000 ? formatBytes(v) : formatCount(v)),
            yAxisFormat: (v) => (isFinite(v) && v > 1000 ? formatBytes(v) : formatCount(v)),
            colors,
          },
        ],
      },
    ],
    live: {
      summary: "#nodeSummary",
      async refresh({ updateStats, summaryEl }) {
        const s = sel();
        const [role, latency, conn, heap, znodes] = await Promise.all([
          prom.fetchInstant(roleExpr(s)),
          prom.fetchInstant(`zookeeper_avg_latency{${s}}`),
          prom.fetchInstant(`zookeeper_num_alive_connections{${s}}`),
          prom.fetchInstant(
            `zookeeper_jvm_memory_bytes_used{${s}} / zookeeper_jvm_memory_bytes_max{${s},area="heap"} * 100`
          ),
          prom.fetchInstant(`zookeeper_znode_count{${s}}`),
        ]);
        const roleN = first(role);
        const heapN = first(heap);
        updateStats({
          statRole: roleN == null ? "—" : roleN >= 1 ? "leader" : "follower",
          statLatency: formatLatencyMs(first(latency)),
          statConn: formatCount(first(conn)),
          statHeap: heapN == null ? "—" : formatPercent(heapN),
          statZnodes: formatCount(first(znodes)),
        });
        if (summaryEl) {
          summaryEl.innerHTML = `<span class="live-dot" aria-hidden="true"></span>${instance} · live`;
        }
      },
    },
  });
}
