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
	name := kivewasm.HookName()
	switch name {
	case "hook_health_check":
		code = runHealth()
	case "hook_plan_order":
		code = runPlan()
	case "hook_cluster_status":
		code = runStatus()
	case "hook_replace_node":
		code = runReplaceNode()
	default:
		extra, ok := dispatchExtra(name)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown hook %s\n", name)
			code = 1
			break
		}
		code = extra
	}
	os.Exit(code)
}
