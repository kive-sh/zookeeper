// This is free and unencumbered software released into the public domain.
// Anyone is free to copy, modify, publish, use, and distribute this software.
// See the LICENSE file (The Unlicense).

package main

import (
	"fmt"
	"os"

	"kivewasm"
)

func main() {
	var code int
	switch kivewasm.HookName() {
	case "hook_health_check":
		code = runHealth()
	case "hook_plan_order":
		code = runPlan()
	case "hook_cluster_status":
		code = runStatus()
	case "hook_replace_node":
		code = runReplaceNode()
	case "hook_replicate_check":
		code = runReplicateCheck()
	default:
		fmt.Fprintf(os.Stderr, "unknown hook %s\n", kivewasm.HookName())
		code = 1
	}
	os.Exit(code)
}
