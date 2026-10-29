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

// status.go prints each ensemble member for hook_cluster_status.

func runStatus() int {
	if !kivewasm.IsOneShot() {
		return 0
	}
	port, err := clientPort()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	list, err := workers()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		return 1
	}
	if len(list) == 0 {
		fmt.Fprintf(os.Stderr, "no workers in kive/job/%s\n", job())
		return 1
	}
	var leader string
	var replicas [][2]string
	var queried string
	for _, host := range list {
		fields := fetchNodeStat(host, port)
		if fields == nil {
			replicas = append(replicas, [2]string{"unreachable", nodeEndpoint(host, list, port, nil)})
			continue
		}
		if queried == "" {
			queried = host
		}
		mode := strings.ToLower(fields["Mode"])
		line := nodeEndpoint(host, list, port, fields)
		if mode == "leader" {
			leader = line
		} else {
			role := mode
			if role == "" {
				role = "unknown"
			}
			replicas = append(replicas, [2]string{role, line})
		}
	}
	if queried == "" {
		fmt.Fprintf(os.Stderr, "failed to fetch stat from %s nodes\n", job())
		return 1
	}
	fmt.Printf("ensemble: %d nodes\n", len(list))
	fmt.Printf("queried: %s:%d\n", queried, port)
	if leader == "" {
		fmt.Printf("master: none\n")
	} else {
		fmt.Printf("master: %s\n", leader)
	}
	if len(replicas) == 0 {
		fmt.Printf("replicas: none\n")
		return 0
	}
	fmt.Printf("replicas:\n")
	for _, item := range replicas {
		fmt.Printf("  - [%s] %s\n", item[0], item[1])
	}
	return 0
}
