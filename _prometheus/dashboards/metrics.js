// Copyright 2025 Kiruba Sankar Swaminathan. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

/**
 * ZooKeeper PromQL + series colors for Observe dashboard plugins.
 * Shared lib module (kind: lib) — not listed on the Dashboards hub.
 */

export const meta = { title: "ZooKeeper metrics", kind: "lib" };

export const ZK_JOB = "zookeeper";
export const RATE_WINDOW = "1m";
export const ELECTION_WINDOW = "5m";

export function escInstance(instance) {
  return String(instance).replace(/\\/g, "\\\\").replace(/"/g, '\\"');
}

export function jobSel(job = ZK_JOB) {
  return `kive_job="${String(job).replace(/\\/g, "\\\\").replace(/"/g, '\\"')}"`;
}

export function instanceSel(instance, job = ZK_JOB) {
  return `instance="${escInstance(instance)}",${jobSel(job)}`;
}

export function byHost(expr) {
  return `label_replace(${expr}, "host", "$1", "instance", "([^:]+):.*")`;
}

export function kind(expr, name) {
  return `label_replace(${expr}, "kind", "${name}", "", "")`;
}

export function formatBytes(v) {
  if (!isFinite(v)) return "—";
  if (v >= 1e9) return `${(v / 1e9).toFixed(2)} GB`;
  if (v >= 1e6) return `${(v / 1e6).toFixed(1)} MB`;
  if (v >= 1e3) return `${(v / 1e3).toFixed(1)} KB`;
  return `${Math.round(v)} B`;
}

export function stripPort(instance) {
  return String(instance || "").split(":")[0] || String(instance || "");
}

export function upExpr(job = ZK_JOB) {
  return `up{${jobSel(job)}}`;
}

/** Presence of zookeeper_synced_followers means this instance is the leader. */
export function leaderExpr(job = ZK_JOB) {
  return `zookeeper_synced_followers{${jobSel(job)}}`;
}

export function latencyExpr(job = ZK_JOB) {
  return `zookeeper_avg_latency{${jobSel(job)}}`;
}

export function connExpr(job = ZK_JOB) {
  return `zookeeper_num_alive_connections{${jobSel(job)}}`;
}

export function heapPctExpr(job = ZK_JOB) {
  const j = jobSel(job);
  return `zookeeper_jvm_memory_bytes_used{${j}} / zookeeper_jvm_memory_bytes_max{${j},area="heap"} * 100`;
}

export function znodeExpr(job = ZK_JOB) {
  return `zookeeper_znode_count{${jobSel(job)}}`;
}

export function watchExpr(job = ZK_JOB) {
  return `zookeeper_watch_count{${jobSel(job)}}`;
}

export function openFdsExpr(job = ZK_JOB) {
  return `zookeeper_open_file_descriptor_count{${jobSel(job)}}`;
}

export function electionsExpr(job = ZK_JOB) {
  return `increase(zookeeper_election_time_count{${jobSel(job)}}[${ELECTION_WINDOW}])`;
}

export function dataSizeExpr(job = ZK_JOB) {
  return `zookeeper_approximate_data_size{${jobSel(job)}}`;
}

export function outstandingExpr(job = ZK_JOB) {
  return `zookeeper_outstanding_requests{${jobSel(job)}}`;
}

export function pendingSyncsExpr(job = ZK_JOB) {
  return `zookeeper_pending_syncs{${jobSel(job)}}`;
}

export function ephemeralsExpr(job = ZK_JOB) {
  const j = jobSel(job);
  return `zookeeper_ephemerals_count{${j}} or zookeeper_ephemeral_count{${j}}`;
}

export function roleExpr(sel) {
  return `(clamp_max(zookeeper_synced_followers{${sel}} + 1, 1) or (up{${sel}} == 1) * 0)`;
}

export function fsyncRateExpr(sel) {
  return `rate(zookeeper_fsynctime_sum{${sel}}[${RATE_WINDOW}])`;
}

export function snapshotRateExpr(sel) {
  return `rate(zookeeper_snapshottime_sum{${sel}}[${RATE_WINDOW}])`;
}

/**
 * Series colors ported from legacy ZooKeeper console dashboards.
 */
export const ZK_COLORS = {
  series: {
    light: { a: "#2563EB", b: "#7C3AED", c: "#059669", d: "#E11D48", e: "#F59E0B", f: "#0EA5E9" },
    dark: { a: "#60A5FA", b: "#A78BFA", c: "#34D399", d: "#FB7185", e: "#FBBF24", f: "#38BDF8" },
  },
  perf: {
    light: {
      latency: "#2563EB", fsync: "#F59E0B", snapshot: "#7C3AED",
      connections: "#059669", open_fds: "#0EA5E9", heap: "#E11D48",
      znodes: "#4F46E5", watches: "#F59E0B", data_size: "#059669",
    },
    dark: {
      latency: "#60A5FA", fsync: "#FBBF24", snapshot: "#A78BFA",
      connections: "#34D399", open_fds: "#38BDF8", heap: "#FB7185",
      znodes: "#818CF8", watches: "#FBBF24", data_size: "#34D399",
    },
  },
  debug: {
    light: {
      outstanding: "#2563EB", pending: "#7C3AED", elections: "#E11D48",
      open_fds: "#0EA5E9", znodes: "#4F46E5", ephemerals: "#F59E0B",
      watches: "#059669", data_size: "#059669",
    },
    dark: {
      outstanding: "#60A5FA", pending: "#A78BFA", elections: "#FB7185",
      open_fds: "#38BDF8", znodes: "#818CF8", ephemerals: "#FBBF24",
      watches: "#34D399", data_size: "#34D399",
    },
  },
  detail: {
    light: {
      latency: "#2563EB", fsync: "#F59E0B", snapshot: "#7C3AED",
      connections: "#059669", open_fds: "#0EA5E9", heap: "#E11D48",
      znodes: "#4F46E5", watches: "#F59E0B", data_size: "#059669", elections: "#E11D48",
    },
    dark: {
      latency: "#60A5FA", fsync: "#FBBF24", snapshot: "#A78BFA",
      connections: "#34D399", open_fds: "#38BDF8", heap: "#FB7185",
      znodes: "#818CF8", watches: "#FBBF24", data_size: "#34D399", elections: "#FB7185",
    },
  },
};

export function pickThemeColors(map) {
  const theme = document.documentElement.getAttribute("data-theme") === "dark" ? "dark" : "light";
  return map[theme] || map.light || map;
}

export function seriesPalette() {
  return Object.values(pickThemeColors(ZK_COLORS.series));
}

export const ENSEMBLE_STATS = [
  { id: "ovUp", label: "Nodes up", suffixId: "ovUpTotal", suffix: "" },
  { id: "ovLeader", label: "Leader" },
  { id: "ovQuorum", label: "Quorum need" },
  { id: "ovLatency", label: "Max latency" },
  { id: "ovConn", label: "Connections" },
  { id: "ovHeap", label: "Max heap" },
];
