//go:build !public

// This is free and unencumbered software released into the public domain.
// Anyone is free to copy, modify, publish, use, and distribute this software.
// See the LICENSE file (The Unlicense).

package main

func dispatchExtra(name string) (int, bool) {
	if name == "hook_test_replicate_check" {
		return runReplicateCheck(), true
	}
	if name == "hook_test_metrics_check" {
		return runMetricsCheck(), true
	}
	return 0, false
}
