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

// health.go checks the local ZooKeeper mode and ensemble majority over TLS srvr.

func fetchSrvr(host string, port int) (string, bool) {
	cert, err := readCert("quorum.crt")
	if err != nil {
		return "", false
	}
	key, err := readCert("quorum.key")
	if err != nil {
		return "", false
	}
	ca, err := readCert("ca-trust.crt")
	if err != nil {
		return "", false
	}
	body, err := kivewasm.NewClient().TLSExchange(host, port, "srvr", cert, key, ca, 5)
	if err != nil || body == "" {
		return "", false
	}
	return body, true
}

func fourLetterRejected(raw string) bool {
	return strings.Contains(raw, "is not executed because it is not in the whitelist")
}

func parseStat(stat string) map[string]string {
	fields := map[string]string{}
	for _, line := range strings.Split(stat, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return fields
}

func serverLabel(host string, list []string) string {
	for i, item := range list {
		if item == host {
			return fmt.Sprintf("server.%d", i+1)
		}
	}
	return host
}

func nodeEndpoint(host string, list []string, port int, stat map[string]string) string {
	mode := "?"
	if stat != nil && stat["Mode"] != "" {
		mode = stat["Mode"]
	}
	line := fmt.Sprintf("%s (%s:%d) state=%s", serverLabel(host, list), host, port, mode)
	if stat != nil && stat["Zxid"] != "" {
		line += " zxid=" + stat["Zxid"]
	}
	return line
}

func fetchNodeStat(host string, port int) map[string]string {
	raw, ok := fetchSrvr(host, port)
	if !ok || fourLetterRejected(raw) {
		return nil
	}
	fields := parseStat(raw)
	if _, exists := fields["Mode"]; !exists {
		return nil
	}
	return fields
}

func activeLeaderIP(list []string, port int) string {
	for _, host := range list {
		raw, ok := fetchSrvr(host, port)
		if !ok {
			continue
		}
		if strings.ToLower(parseStat(raw)["Mode"]) == "leader" {
			return host
		}
	}
	return ""
}

var readyModes = map[string]bool{
	"leader": true, "follower": true, "observer": true, "standalone": true,
}

func assertLocalHealthy() (string, error) {
	workerIP := strings.TrimSpace(kivewasm.AllocationIP())
	if workerIP == "" {
		return "", fmt.Errorf("ALLOCATION_IP is not set")
	}
	port, err := clientPort()
	if err != nil {
		return "", err
	}
	raw, ok := fetchSrvr(workerIP, port)
	if !ok {
		return "", fmt.Errorf("%s: zookeeper srvr unreachable on port %d (TLS)", workerIP, port)
	}
	if fourLetterRejected(raw) {
		text := strings.TrimSpace(raw)
		if len(text) > 200 {
			text = text[:200]
		}
		return "", fmt.Errorf("%s: zookeeper srvr rejected: %s", workerIP, text)
	}
	mode := strings.ToLower(strings.TrimSpace(parseStat(raw)["Mode"]))
	if mode == "" {
		text := strings.TrimSpace(raw)
		if len(text) > 200 {
			text = text[:200]
		}
		return "", fmt.Errorf("%s: srvr response missing Mode (still starting?): %q", workerIP, text)
	}
	if mode == "looking" {
		return "", fmt.Errorf("%s: Mode=looking (leader election in progress; need peers for quorum)", workerIP)
	}
	if !readyModes[mode] {
		return "", fmt.Errorf("%s: unexpected Mode=%q (want leader/follower/standalone)", workerIP, mode)
	}
	return mode, nil
}

func assertEnsembleMajority() (int, string, error) {
	list, err := workers()
	if err != nil {
		return 0, "", err
	}
	if len(list) == 0 {
		return 0, "", fmt.Errorf("no workers in kive/job/%s", job())
	}
	port, err := clientPort()
	if err != nil {
		return 0, "", err
	}
	modes := map[string]string{}
	for _, host := range list {
		fields := fetchNodeStat(host, port)
		if fields == nil {
			continue
		}
		mode := strings.ToLower(strings.TrimSpace(fields["Mode"]))
		if readyModes[mode] {
			modes[host] = mode
		}
	}
	majority := len(list)/2 + 1
	if len(modes) < majority {
		return 0, "", fmt.Errorf("zookeeper quorum incomplete: %d/%d with Mode (need %d)", len(modes), len(list), majority)
	}
	var leaders []string
	for host, mode := range modes {
		if mode == "leader" {
			leaders = append(leaders, host)
		}
	}
	if len(list) == 1 {
		if len(leaders) > 0 {
			return len(modes), leaders[0], nil
		}
		return len(modes), list[0], nil
	}
	if len(leaders) == 0 {
		return 0, "", fmt.Errorf("zookeeper ensemble has no leader")
	}
	if len(leaders) > 1 {
		return 0, "", fmt.Errorf("zookeeper ensemble reported multiple leaders: %v", leaders)
	}
	return len(modes), leaders[0], nil
}

func runHealth() int {
	workerIP := kivewasm.AllocationIP()
	if _, err := assertLayout(nil); err != nil {
		fmt.Fprintf(os.Stderr, "%s health check failed on %s: %v\n", job(), workerIP, err)
		return 1
	}
	mode, err := assertLocalHealthy()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s health check failed on %s: %v\n", job(), workerIP, err)
		return 1
	}
	logf("%s: mode=%s", workerIP, mode)
	list, err := workers()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s health check failed on %s: %v\n", job(), workerIP, err)
		return 1
	}
	if len(list) == 1 {
		if mode != "standalone" && mode != "leader" {
			fmt.Fprintf(os.Stderr, "%s health check failed on %s: %s: single-node Mode=%q (want standalone or leader)\n", job(), workerIP, workerIP, mode)
			return 1
		}
		return 0
	}
	ready, leader, err := assertEnsembleMajority()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s health check failed on %s: %v\n", job(), workerIP, err)
		return 1
	}
	shown := leader
	if shown == "" {
		shown = "?"
	}
	logf("ensemble majority ok (%d nodes, leader=%s)", ready, shown)
	return 0
}
