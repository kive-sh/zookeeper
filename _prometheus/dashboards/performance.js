// Copyright 2025 Kiruba Sankar Swaminathan. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

/**
 * ZooKeeper performance — latency, fsync/snapshot, connections, heap, znodes, data size.
 */

import {
  ZK_COLORS,
  ZK_JOB,
  byHost,
  connExpr,
  dataSizeExpr,
  formatBytes,
  heapPctExpr,
  jobSel,
  kind,
  latencyExpr,
  leaderExpr,
  openFdsExpr,
  pickThemeColors,
  seriesPalette,
  stripPort,
  watchExpr,
  znodeExpr,
} from "./metrics.js";

export const meta = { title: "Performance", kind: "list" };

function first(rows) {
  if (!rows?.length) return null;
  const n = parseFloat(rows[0].value[1]);
  return isFinite(n) ? n : null;
}

function maxValue(rows) {
  let value = null;
  (rows || []).forEach((row) => {
    const n = parseFloat(row.value[1]);
    if (isFinite(n) && (value == null || n > value)) value = n;
  });
  return value;
}

function sumValue(rows) {
  let total = 0;
  (rows || []).forEach((row) => {
    const n = parseFloat(row.value[1]);
    if (isFinite(n)) total += n;
  });
  return total;
}

export default async function render(ctx) {
  const { job = ZK_JOB, prom, kit } = ctx;
  const { buildDashboard, formatCount, formatLatencyMs, formatPercent } = kit;
  const j = jobSel(job);

  if (
    !(await ctx.requirePrometheus({
      retry: () => render(ctx),
      errorTitle: "Could not load performance",
    }))
  ) {
    return;
  }

  const palette = () => seriesPalette();
  const perfColors = () => pickThemeColors(ZK_COLORS.perf);

  await buildDashboard(ctx, {
    summary: { id: "perfSummary", loading: "Loading performance…" },
    stats: [
      { id: "statLeader", label: "Leader" },
      { id: "statLatency", label: "Max avg latency" },
      { id: "statConn", label: "Total connections" },
      { id: "statHeap", label: "Max heap" },
      { id: "statZnodes", label: "Max znodes" },
      { id: "statWatches", label: "Total watches" },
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
            title: "Request latency",
            expr: () => byHost(latencyExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "latency",
            colorPool: palette,
          },
          {
            id: "ioGraph",
            title: "Fsync & snapshot time rate",
            expr: () =>
              `(${kind(`sum by (instance) (rate(zookeeper_fsynctime_sum{${j}}[1m]))`, "fsync")} or ${kind(`sum by (instance) (rate(zookeeper_snapshottime_sum{${j}}[1m]))`, "snapshot")})`,
            labelKey: "kind",
            keys: ["fsync", "snapshot"],
            plotType: "line",
            includeZero: true,
            format: "count",
            colors: perfColors,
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
              `(${kind(byHost(connExpr(job)), "connections")} or ${kind(byHost(openFdsExpr(job)), "open_fds")})`,
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
          {
            id: "heapGraph",
            title: "JVM heap usage",
            expr: () => byHost(heapPctExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "percent",
            colorPool: palette,
          },
        ],
      },
      {
        id: "data",
        title: "Data",
        cols: 2,
        charts: [
          {
            id: "dataGraph",
            title: "Znodes & watches",
            expr: () =>
              `(${kind(byHost(znodeExpr(job)), "znodes")} or ${kind(byHost(watchExpr(job)), "watches")})`,
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
          {
            id: "sizeGraph",
            title: "Approximate data size",
            expr: () => byHost(dataSizeExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            yFormat: formatBytes,
            yAxisFormat: formatBytes,
            colorPool: palette,
          },
        ],
      },
    ],
    live: {
      summary: "#perfSummary",
      async refresh({ updateStats, summaryEl }) {
        const [leader, latency, conn, heap, znodes, watches] = await Promise.all([
          prom.fetchInstant(
            `label_replace(zookeeper_synced_followers{${j}}, "host", "$1", "instance", "([^:]+):.*")`
          ),
          prom.fetchInstant(latencyExpr(job)),
          prom.fetchInstant(connExpr(job)),
          prom.fetchInstant(heapPctExpr(job)),
          prom.fetchInstant(znodeExpr(job)),
          prom.fetchInstant(watchExpr(job)),
        ]);
        const leaderHost =
          leader[0]?.metric?.host || stripPort(leader[0]?.metric?.instance) || "none";
        const heapN = maxValue(heap);
        updateStats({
          statLeader: leaderHost,
          statLatency: formatLatencyMs(maxValue(latency)),
          statConn: formatCount(sumValue(conn)),
          statHeap: heapN == null ? "—" : formatPercent(heapN),
          statZnodes: formatCount(maxValue(znodes)),
          statWatches: formatCount(sumValue(watches)),
        });
        if (summaryEl) {
          summaryEl.innerHTML = `<span class="live-dot" aria-hidden="true"></span>Request latency, persistence, connections, and JVM behavior · live`;
        }
      },
    },
  });
}
