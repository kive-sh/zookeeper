//go:build !public

// This is free and unencumbered software released into the public domain.
// Anyone is free to copy, modify, publish, use, and distribute this software.
// See the LICENSE file (The Unlicense).

package main

import "testing"

func TestExpositionHasSample(t *testing.T) {
	if !expositionHasSample("# HELP zk_up\nzk_up 1\n") {
		t.Fatal("expected a sample line")
	}
	if expositionHasSample("# HELP only\n\n# TYPE x counter\n") {
		t.Fatal("comments are not samples")
	}
	if expositionHasSample("   \n") {
		t.Fatal("blank body")
	}
}

func TestAvgLatencyPresent(t *testing.T) {
	if !metricPresent("# HELP avg_latency\navg_latency 0\n", "avg_latency") {
		t.Fatal("expected avg_latency")
	}
	if metricPresent("jvm_memory_bytes_used 1\n", "avg_latency") {
		t.Fatal("jvm metrics are not the server")
	}
	if !metricPresent("avg_latency{quantile=\"0.5\"} 1\n", "avg_latency") {
		t.Fatal("expected a labeled avg_latency")
	}
}
