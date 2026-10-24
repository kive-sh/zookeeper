// This is free and unencumbered software released into the public domain.
// Anyone is free to copy, modify, publish, use, and distribute this software.
// See the LICENSE file (The Unlicense).

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"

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
	default:
		fmt.Fprintf(os.Stderr, "unknown hook %s\n", kivewasm.HookName())
		code = 1
	}
	os.Exit(code)
}

func job() string { return kivewasm.JobName() }

func logf(format string, args ...any) {
	fmt.Printf("[%s] %s\n", job(), fmt.Sprintf(format, args...))
}

func kv(namespace, key string) (string, error) {
	return kivewasm.NewClient().GetStoreValue(namespace, key)
}

func workers() ([]string, error) {
	raw, err := kv("kive/job/"+job(), "workers")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out, nil
}

func leaderIP() (string, error) {
	raw, err := kv("kive/job/"+job(), "worker_0")
	return strings.TrimSpace(raw), err
}

func standalone() (bool, error) {
	raw, err := kivewasm.NewClient().LookupStoreValue("vars/bucket/job/"+job(), "standalone")
	if err != nil {
		return false, err
	}
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("standalone %q is invalid (want true or empty)", value)
	}
}

func assertLayout(list []string) ([]string, error) {
	if list == nil {
		var err error
		list, err = workers()
		if err != nil {
			return nil, err
		}
	}
	alone, err := standalone()
	if err != nil {
		return nil, err
	}
	if alone {
		if len(list) != 1 {
			return nil, fmt.Errorf("%s standalone allows one worker, got %d", job(), len(list))
		}
		return list, nil
	}
	if len(list) < 3 {
		return nil, fmt.Errorf("%s needs at least 3 workers, got %v", job(), list)
	}
	return list, nil
}

func clientPort() (int, error) {
	raw, err := kv("kive/bucket", job()+"_port_client")
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(raw))
}

func readCert(name string) ([]byte, error) {
	for _, path := range []string{"certs/" + name, "/certs/" + name} {
		raw, err := os.ReadFile(path)
		if err == nil {
			return raw, nil
		}
	}
	return nil, fmt.Errorf("missing cert %s", name)
}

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
	alone, err := standalone()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s health check failed on %s: %v\n", job(), workerIP, err)
		return 1
	}
	if alone {
		if mode != "standalone" && mode != "leader" {
			fmt.Fprintf(os.Stderr, "%s health check failed on %s: %s: standalone Mode=%q (want standalone or leader)\n", job(), workerIP, workerIP, mode)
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
	alone, err := standalone()
	if err != nil {
		return err
	}
	if alone {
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
