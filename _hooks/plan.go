// This is free and unencumbered software released into the public domain.
// Anyone is free to copy, modify, publish, use, and distribute this software.
// See the LICENSE file (The Unlicense).

package main

import (
	"fmt"
	"os"
	"strings"

	"kivewasm"
)

// plan.go writes rollout_order. A live ensemble leader deploys last.

func pyList(items []string) string {
	quoted := make([]string, len(items))
	for i, item := range items {
		quoted[i] = "'" + item + "'"
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}

func runPlan() int {
	if err := plan(); err != nil {
		fmt.Fprintf(os.Stderr, "%s rollout_order failed: %v\n", job(), err)
		return 1
	}
	return 0
}

func plan() error {
	list, err := assertLayout(nil)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		return fmt.Errorf("no workers in kive/job/%s", job())
	}
	leader, err := leaderIP()
	if err != nil {
		return err
	}
	if kivewasm.AllocationIP() != leader {
		return nil
	}
	if len(list) == 1 {
		logf("rollout_order: single -> %s", pyList(list))
		return kivewasm.NewClient().PutRolloutOrder(list)
	}
	port, err := clientPort()
	if err != nil {
		return err
	}
	var elected string
	if activeLeaderIP(list, port) != "" {
		elected = activeLeaderIP(list, port)
	}
	var order []string
	if elected != "" && contains(list, elected) {
		for _, ip := range list {
			if ip != elected {
				order = append(order, ip)
			}
		}
		order = append(order, elected)
		logf("rollout_order: rolling upgrade, leader %s last -> %s", elected, pyList(order))
	} else {
		bootstrap, err := leaderIP()
		if err != nil {
			return err
		}
		order = append(order, bootstrap)
		for _, ip := range list {
			if ip != bootstrap {
				order = append(order, ip)
			}
		}
		logf("rollout_order: first deploy, %s first -> %s", bootstrap, pyList(order))
	}
	return kivewasm.NewClient().PutRolloutOrder(order)
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}
