// Copyright 2025 Kiruba Sankar Swaminathan. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

/**
 * ZooKeeper health — quorum, availability, latency, heap, elections, FDs.
 */

import {
  ZK_JOB,
  byHost,
  connExpr,
  electionsExpr,
  heapPctExpr,
  jobSel,
  latencyExpr,
  leaderExpr,
  openFdsExpr,
  seriesPalette,
  stripPort,
  upExpr,
} from "./metrics.js";

export const meta = { title: "Health", kind: "list" };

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

export default async function render(ctx) {
  const { job = ZK_JOB, prom, kit } = ctx;
  const { buildDashboard, formatCount, formatLatencyMs, formatPercent } = kit;
  const j = jobSel(job);

  if (
    !(await ctx.requirePrometheus({
      retry: () => render(ctx),
      errorTitle: "Could not load health",
    }))
  ) {
    return;
  }

  const palette = () => seriesPalette();

  await buildDashboard(ctx, {
    summary: { id: "healthSummary", loading: "Loading health…" },
    stats: [
      { id: "statUp", label: "Nodes up" },
      { id: "statLeader", label: "Leader" },
      { id: "statQuorum", label: "Quorum required" },
      { id: "statLatency", label: "Max latency" },
      { id: "statHeap", label: "Max heap" },
      { id: "statElections", label: "Elections (5m)" },
    ],
    timeBar: { initial: "1h" },
    sections: [
      {
        id: "avail",
        title: "Availability",
        cols: 2,
        charts: [
          {
            id: "upGraph",
            title: "Node availability",
            expr: () => byHost(upExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
          {
            id: "latencyGraph",
            title: "Average request latency",
            expr: () => byHost(latencyExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "latency",
            colorPool: palette,
          },
        ],
      },
      {
        id: "resources",
        title: "Resources",
        cols: 2,
        charts: [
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
          {
            id: "connGraph",
            title: "Client connections",
            expr: () => byHost(connExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
        ],
      },
      {
        id: "raft",
        title: "Elections & descriptors",
        cols: 2,
        charts: [
          {
            id: "electionGraph",
            title: "Leader elections",
            expr: () => byHost(electionsExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
          {
            id: "fdGraph",
            title: "Open file descriptors",
            expr: () => byHost(openFdsExpr(job)),
            labelKey: "host",
            topN: 8,
            plotType: "line",
            includeZero: true,
            format: "count",
            colorPool: palette,
          },
        ],
      },
    ],
    live: {
      summary: "#healthSummary",
      async refresh({ updateStats, summaryEl }) {
        const [up, total, leader, latency, heap, elections] = await Promise.all([
          prom.fetchInstant(`count(up{${j}} == 1)`),
          prom.fetchInstant(`count(up{${j}})`),
          prom.fetchInstant(
            `label_replace(zookeeper_synced_followers{${j}}, "host", "$1", "instance", "([^:]+):.*")`
          ),
          prom.fetchInstant(latencyExpr(job)),
          prom.fetchInstant(heapPctExpr(job)),
          prom.fetchInstant(`sum(increase(zookeeper_election_time_count{${j}}[5m]))`),
        ]);
        const upN = first(up) || 0;
        const totalN = first(total) || 0;
        const leaderHost =
          leader[0]?.metric?.host || stripPort(leader[0]?.metric?.instance) || "none";
        const heapN = maxValue(heap);
        updateStats({
          statUp: `${Math.round(upN)}/${Math.round(totalN)}`,
          statLeader: leaderHost,
          statQuorum: String(Math.floor(totalN / 2) + 1),
          statLatency: formatLatencyMs(maxValue(latency)),
          statHeap: heapN == null ? "—" : formatPercent(heapN),
          statElections: formatCount(first(elections) || 0),
        });
        if (summaryEl) {
          summaryEl.innerHTML = `<span class="live-dot" aria-hidden="true"></span>${Math.round(upN)} of ${Math.round(totalN)} nodes up · live`;
        }
      },
    },
  });
}
