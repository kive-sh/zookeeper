// This is free and unencumbered software released into the public domain.
// Anyone is free to copy, modify, publish, use, and distribute this software.
// See the LICENSE file (The Unlicense).

package main

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"kivewasm"
)

const replaceCanary = "/kive_replace_canary"

var serverLine = regexp.MustCompile(`^server\.(\d+)=([^:\s]+):(\d+):(\d+)`)

type zkServer struct {
	ID       int
	Host     string
	Peer     string
	Election string
}

func runReplaceNode() int {
	if err := replaceNode(); err != nil {
		fmt.Fprintf(os.Stderr, "%s node replacement failed: %v\n", job(), err)
		return 1
	}
	return 0
}

func replaceNode() error {
	switch kivewasm.HookEvent() {
	case "cli":
		return requestReplace()
	case "pre_deploy":
		if !kivewasm.IsOneShot() {
			return nil
		}
		return preDeployReplace()
	case "post_deploy":
		if !kivewasm.IsOneShot() {
			return nil
		}
		return postDeployReplace()
	default:
		return nil
	}
}

func requestReplace() error {
	flag, err := replaceFlag()
	if err != nil {
		return err
	}
	switch flag {
	case "requested":
		logf("node replacement already requested")
		return nil
	case "staged":
		logf("node replacement already staged; next deploy will finish it")
		return nil
	case "":
		if err := kivewasm.NewClient().PutJobSecret("replace_node", "requested"); err != nil {
			return err
		}
		logf("node replacement requested; next deploy will apply it")
		return nil
	default:
		return fmt.Errorf("replace_node=%q", flag)
	}
}

func replaceFlag() (string, error) {
	value, err := kivewasm.NewClient().LookupStoreValue("secrets/job/"+job(), "replace_node", 0)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(value), nil
}

func preDeployReplace() error {
	flag, err := replaceFlag()
	if err != nil {
		return err
	}
	catalog, err := workers()
	if err != nil {
		return err
	}
	port, err := clientPort()
	if err != nil {
		return err
	}
	if flag == "" {
		if err := admitUnflaggedLeave(catalog, port); err != nil {
			return err
		}
		if err := refuseUnflaggedRemoval(catalog, port); err != nil {
			return err
		}
		return admitUnflaggedJoin(catalog, port)
	}
	if flag == "staged" {
		logf("node replacement already staged")
		return nil
	}
	if flag != "requested" {
		return fmt.Errorf("replace_node=%q", flag)
	}
	configured, err := configuredEnsemble(catalog, port)
	if err != nil {
		return err
	}
	removed, added, err := membershipDiff(configured, catalog)
	if err != nil {
		return err
	}
	if err := spareDataEmpty(added.Host); err != nil {
		return err
	}
	answering := answeringHosts(configured, port)
	live := hostUp(removed.Host, port)
	if live {
		if len(answering) < 3 {
			return fmt.Errorf("live replacement needs 3 answering members, got %d", len(answering))
		}
		if err := ensureFollower(removed.Host, configured, port); err != nil {
			return err
		}
	} else {
		var leader string
		for attempt := 0; attempt < 30; attempt++ {
			answering = answeringHosts(configured, port)
			leader = activeLeaderIP(hostsOf(configured), port)
			if len(answering) >= 2 && leader != "" && leader != removed.Host {
				break
			}
			_, _ = kivewasm.NewClient().RunSSH(kivewasm.AllocationIP(), "sleep 2", "", 10)
		}
		if len(answering) < 2 {
			return fmt.Errorf("dead replacement needs 2 answering members, got %d", len(answering))
		}
		if leader == "" || leader == removed.Host {
			return fmt.Errorf("dead replacement has no leader among survivors")
		}
	}
	if err := writeCanary(configured, port); err != nil {
		return err
	}
	spec := reconfigMembers(configured, removed, added)
	if err := reconfigServer(configured, removed, added, port); err != nil {
		return err
	}
	// ZOO_MY_ID is the allocation index. A spare inherits the departed server
	// id, which is not that index, so write myid before the unit starts.
	if err := seedSpareIdentity(added.Host, spec); err != nil {
		return err
	}
	client := kivewasm.NewClient()
	if err := client.PutJobVariable("replace_removed", removed.Host); err != nil {
		return err
	}
	if err := client.PutJobVariable("replace_added", added.Host); err != nil {
		return err
	}
	if err := client.PutJobSecret("replace_node", "staged"); err != nil {
		return err
	}
	logf("node replacement staged %s -> %s", removed.Host, added.Host)
	return nil
}

func refuseUnflaggedRemoval(catalog []string, port int) error {
	for _, host := range catalog {
		raw, ok := fetch4lw(host, port, "conf")
		if !ok {
			continue
		}
		for _, server := range parseServers(raw) {
			if contains(catalog, server.Host) {
				continue
			}
			if !hostUp(server.Host, port) {
				continue
			}
			return fmt.Errorf("member %s is live but not in the catalog; set replace_node before removing it", server.Host)
		}
	}
	return nil
}

// admitUnflaggedLeave reconfigs the ensemble down when the catalog only
// shrinks. A join, or a catalog that already matches, is left alone. A
// departure mixed with a join still fails in refuseUnflaggedRemoval.
func admitUnflaggedLeave(catalog []string, port int) error {
	configured, err := configuredEnsemble(catalog, port)
	if err != nil {
		return nil
	}
	spec, left, err := leaveMembers(configured, catalog)
	if err != nil {
		return err
	}
	if spec == "" {
		return nil
	}
	if err := reconfigJoin(configured, spec, nil, port); err != nil {
		return err
	}
	for _, host := range left {
		logf("server left %s", host)
	}
	return nil
}

func leaveMembers(configured []zkServer, catalog []string) (spec string, left []string, err error) {
	byHost := map[string]zkServer{}
	for _, server := range configured {
		byHost[server.Host] = server
	}
	if len(configured) == 0 {
		return "", nil, fmt.Errorf("no ensemble member returned conf")
	}
	added := 0
	members := make([]string, 0, len(catalog))
	for _, host := range catalog {
		server, ok := byHost[host]
		if !ok {
			added++
			continue
		}
		members = append(members, fmt.Sprintf("server.%d=%s:%s:%s", server.ID, server.Host, server.Peer, server.Election))
	}
	for _, server := range configured {
		if !contains(catalog, server.Host) {
			left = append(left, server.Host)
		}
	}
	if len(left) == 0 || added > 0 {
		return "", nil, nil
	}
	return strings.Join(members, ","), left, nil
}

// admitUnflaggedJoin publishes new servers when the catalog only grows.
// First deploy, where no member answers, stays a no-op. A departure is left
// to refuseUnflaggedRemoval.
func admitUnflaggedJoin(catalog []string, port int) error {
	configured, err := configuredEnsemble(catalog, port)
	if err != nil {
		return nil
	}
	spec, added, removed, err := joinMembers(configured, catalog)
	if err != nil {
		return err
	}
	if removed > 0 || len(added) == 0 {
		return nil
	}
	for _, host := range added {
		if err := spareDataEmpty(host); err != nil {
			return err
		}
	}
	if err := reconfigJoin(configured, spec, added, port); err != nil {
		return err
	}
	for _, host := range added {
		if err := seedSpareIdentity(host, spec); err != nil {
			return err
		}
		logf("server joined %s", host)
	}
	return nil
}

func joinMembers(configured []zkServer, catalog []string) (spec string, added []string, removed int, err error) {
	byHost := map[string]zkServer{}
	for _, server := range configured {
		byHost[server.Host] = server
		if !contains(catalog, server.Host) {
			removed++
		}
	}
	if len(configured) == 0 {
		return "", nil, removed, fmt.Errorf("no ensemble member returned conf")
	}
	peer := configured[0].Peer
	election := configured[0].Election
	next := 0
	for _, server := range configured {
		if server.ID > next {
			next = server.ID
		}
	}
	members := make([]string, 0, len(catalog))
	for _, host := range catalog {
		server, ok := byHost[host]
		if !ok {
			next++
			added = append(added, host)
			members = append(members, fmt.Sprintf("server.%d=%s:%s:%s", next, host, peer, election))
			continue
		}
		members = append(members, fmt.Sprintf("server.%d=%s:%s:%s", server.ID, server.Host, server.Peer, server.Election))
	}
	if removed > 0 || len(added) == 0 {
		return "", added, removed, nil
	}
	return strings.Join(members, ","), added, 0, nil
}

func reconfigJoin(configured []zkServer, spec string, added []string, port int) error {
	host := ""
	for _, server := range configured {
		if !hostUp(server.Host, port) {
			continue
		}
		if host == "" || strings.ToLower(modeOf(server.Host, port)) == "leader" {
			host = server.Host
		}
		if strings.ToLower(modeOf(server.Host, port)) == "leader" {
			break
		}
	}
	if host == "" {
		return fmt.Errorf("no survivor available for reconfig")
	}
	out, err := zkCli(host, port, "reconfig -members "+spec)
	if err != nil {
		return fmt.Errorf("reconfig: %w (%s)", err, trimZK(out))
	}
	for _, addedHost := range added {
		if !strings.Contains(out, addedHost) {
			return fmt.Errorf("reconfig did not publish %s: %s", addedHost, trimZK(out))
		}
	}
	return nil
}

func postDeployReplace() error {
	flag, err := replaceFlag()
	if err != nil {
		return err
	}
	if flag == "" {
		return nil
	}
	if flag != "staged" {
		return fmt.Errorf("replace_node=%q during post_deploy", flag)
	}
	catalog, err := workers()
	if err != nil {
		return err
	}
	port, err := clientPort()
	if err != nil {
		return err
	}
	removed, err := kivewasm.NewClient().LookupStoreValue("vars/job/"+job(), "replace_removed", 0)
	if err != nil {
		return err
	}
	added, err := kivewasm.NewClient().LookupStoreValue("vars/job/"+job(), "replace_added", 0)
	if err != nil {
		return err
	}
	removed = strings.TrimSpace(removed)
	added = strings.TrimSpace(added)
	var ready int
	var leader string
	for attempt := 0; attempt < 30; attempt++ {
		ready = 0
		leader = ""
		for _, host := range catalog {
			fields := fetchNodeStat(host, port)
			if fields == nil {
				continue
			}
			ready++
			if strings.ToLower(fields["Mode"]) == "leader" {
				leader = host
			}
		}
		if ready == len(catalog) && leader != "" && canaryOn(catalog, port) == nil {
			break
		}
		_, _ = kivewasm.NewClient().RunSSH(kivewasm.AllocationIP(), "sleep 2", "", 10)
	}
	if ready != len(catalog) || leader == "" {
		return fmt.Errorf("replacement ensemble not ready: %d/%d up leader=%q", ready, len(catalog), leader)
	}
	if err := canaryOn(catalog, port); err != nil {
		return err
	}
	configured, err := configuredEnsemble(catalog, port)
	if err != nil {
		return err
	}
	got := map[string]struct{}{}
	for _, server := range configured {
		got[server.Host] = struct{}{}
	}
	if removed != "" {
		if _, ok := got[removed]; ok {
			return fmt.Errorf("removed member %s is still in the ensemble", removed)
		}
	}
	for _, host := range catalog {
		if _, ok := got[host]; !ok {
			return fmt.Errorf("catalog member %s is not in the ensemble", host)
		}
	}
	if added != "" {
		if _, ok := got[added]; !ok {
			return fmt.Errorf("spare %s did not join", added)
		}
	}
	client := kivewasm.NewClient()
	if err := client.DeleteJobSecret("replace_node"); err != nil {
		return err
	}
	_ = client.DeleteJobVariable("replace_removed")
	_ = client.DeleteJobVariable("replace_added")
	logf("canary ok")
	logf("node replacement applied")
	return nil
}

func configuredEnsemble(catalog []string, port int) ([]zkServer, error) {
	for _, host := range catalog {
		raw, ok := fetch4lw(host, port, "conf")
		if !ok {
			continue
		}
		servers := parseServers(raw)
		if len(servers) > 0 {
			return servers, nil
		}
	}
	return nil, fmt.Errorf("no ensemble member returned conf")
}

func membershipDiff(configured []zkServer, catalog []string) (zkServer, zkServer, error) {
	inCatalog := map[string]struct{}{}
	for _, host := range catalog {
		inCatalog[host] = struct{}{}
	}
	inConfig := map[string]zkServer{}
	var removed []zkServer
	for _, server := range configured {
		inConfig[server.Host] = server
		if _, ok := inCatalog[server.Host]; !ok {
			removed = append(removed, server)
		}
	}
	var added []zkServer
	for _, host := range catalog {
		if _, ok := inConfig[host]; ok {
			continue
		}
		added = append(added, zkServer{Host: host})
	}
	if len(removed) != 1 || len(added) != 1 {
		return zkServer{}, zkServer{}, fmt.Errorf("replacement needs exactly one removed and one new host, removed=%d added=%d", len(removed), len(added))
	}
	added[0].Peer = removed[0].Peer
	added[0].Election = removed[0].Election
	added[0].ID = removed[0].ID
	return removed[0], added[0], nil
}

func spareDataEmpty(host string) error {
	bucketID, err := kivewasm.NewClient().GetStoreValue("kive/bucket", "bucket_id", 0)
	if err != nil {
		return err
	}
	bucketID = strings.TrimSpace(bucketID)
	dir := fmt.Sprintf("/opt/kive/%s/jobs/%s/data", bucketID, job())
	result, err := kivewasm.NewClient().RunSSH(host, spareEmptyCommand(dir), "", 30)
	if err != nil {
		return err
	}
	if strings.Contains(result.Stdout, "not-empty") {
		return fmt.Errorf("spare %s data directory is not empty", host)
	}
	if result.ExitCode != 0 {
		detail := strings.TrimSpace(result.Stderr + " " + result.Stdout)
		return fmt.Errorf("spare %s data check failed: %s", host, detail)
	}
	return nil
}

// spareEmptyCommand is one argv for `timeout`. The runtime prefixes
// `sudo -E timeout N`, so a bare `if` is a syntax error (`then` is unexpected).
func spareEmptyCommand(dir string) string {
	// myid and zoo.cfg.dynamic are the identity written before start. Empty
	// directories do not count. Ensemble state (snapshots, txn logs) does.
	script := fmt.Sprintf("if [ ! -d %s ]; then exit 0; fi; leftover=$(find %s -mindepth 1 ! -type d ! -path %s ! -path %s ! -path %s ! -path %s -print -quit); if [ -n \"$leftover\" ]; then echo not-empty; exit 1; fi; exit 0",
		shQuote(dir), shQuote(dir), shQuote(dir+"/myid"), shQuote(dir+"/zoo.cfg"), shQuote(dir+"/zoo.cfg.dynamic"), shQuote(dir+"/data/myid"))
	return "bash -c " + shQuote(script)
}

// seedSpareIdentity writes the published membership and this host's server id
// before the unit starts. The image writes ZOO_MY_ID only when myid is absent,
// and that env is the allocation index, not the id reconfig assigned.
func seedSpareIdentity(host, spec string) error {
	id, err := serverID(spec, host)
	if err != nil {
		return err
	}
	bucketID, err := kivewasm.NewClient().GetStoreValue("kive/bucket", "bucket_id", 0)
	if err != nil {
		return err
	}
	bucketID = strings.TrimSpace(bucketID)
	dir := fmt.Sprintf("/opt/kive/%s/jobs/%s/data", bucketID, job())
	body := strings.ReplaceAll(spec, ",", "\n") + "\n"
	result, err := kivewasm.NewClient().RunSSH(host, seedIdentityCommand(dir, id, body), "", 30)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		detail := strings.TrimSpace(result.Stderr + " " + result.Stdout)
		return fmt.Errorf("seed %s server id %d: %s", host, id, detail)
	}
	logf("seeded %s as server.%d", host, id)
	return nil
}

func quadletCtl(verb, quotedUnit string) string {
	// Root owns the system unit. Rootless Podman owns the user unit, and a
	// systemctl restart without --user is denied by polkit. The hook SSH
	// path prefixes the command with timeout, which needs an executable, so
	// the branch runs under bash -c.
	script := `if [ "$(id -u)" -eq 0 ]; then systemctl ` + verb + ` ` + quotedUnit +
		`; else export XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-/run/user/$(id -u)}"; systemctl --user ` + verb + ` ` + quotedUnit + `; fi`
	return "bash -c " + shQuote(script)
}

func serverID(spec, host string) (int, error) {
	for _, server := range parseServers(strings.ReplaceAll(spec, ",", "\n")) {
		if server.Host == host {
			return server.ID, nil
		}
	}
	return 0, fmt.Errorf("membership has no server id for %s", host)
}

// The entrypoint reads zoo.cfg.dynamic from ./data. ZooKeeper reads myid from
// dataDir, which is ./data/data (ZOO_DATA_DIR).
func seedIdentityCommand(dir string, id int, body string) string {
	dataDir := dir + "/data"
	dynamic := shQuote(dir + "/zoo.cfg.dynamic")
	myid := shQuote(dataDir + "/myid")
	script := fmt.Sprintf("mkdir -p %s && chown 1000:1000 %s %s && printf %%s %s > %s && printf %%s %s > %s && chown 1000:1000 %s %s && chmod 644 %s %s",
		shQuote(dataDir), shQuote(dir), shQuote(dataDir), shQuote(body), dynamic, shQuote(strconv.Itoa(id)+"\n"), myid, dynamic, myid, dynamic, myid)
	return "bash -c " + shQuote(script)
}

func ensureFollower(removed string, configured []zkServer, port int) error {
	leader := activeLeaderIP(hostsOf(configured), port)
	if leader == "" {
		return fmt.Errorf("ensemble has no leader")
	}
	if leader != removed {
		return nil
	}
	bucketID, err := kivewasm.NewClient().GetStoreValue("kive/bucket", "bucket_id", 0)
	if err != nil {
		return err
	}
	unit := strings.TrimSpace(bucketID) + "-" + job() + ".service"
	result, err := kivewasm.NewClient().RunSSH(removed, quadletCtl("restart", shQuote(unit)), "", 180)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("step down leader %s: %s", removed, strings.TrimSpace(result.Stderr+result.Stdout))
	}
	for attempt := 0; attempt < 30; attempt++ {
		leader = activeLeaderIP(hostsOf(configured), port)
		up := len(answeringHosts(configured, port))
		if leader != "" && leader != removed && up >= 3 {
			return nil
		}
		_, _ = kivewasm.NewClient().RunSSH(kivewasm.AllocationIP(), "sleep 2", "", 10)
	}
	return fmt.Errorf("removed member %s is still the leader", removed)
}

func writeCanary(configured []zkServer, port int) error {
	host := activeLeaderIP(hostsOf(configured), port)
	if host == "" {
		for _, server := range configured {
			if hostUp(server.Host, port) {
				host = server.Host
				break
			}
		}
	}
	if host == "" {
		return fmt.Errorf("no member available to write the canary")
	}
	out, err := zkCli(host, port, "create "+replaceCanary+" ok")
	if err != nil && !zkNodeExists(out) {
		return err
	}
	if !strings.Contains(out, "Created "+replaceCanary) && !zkNodeExists(out) {
		return fmt.Errorf("canary create on %s: %s", host, trimZK(out))
	}
	return nil
}

func zkNodeExists(out string) bool {
	return strings.Contains(out, "NodeExists") || strings.Contains(out, "Node already exists")
}

func canaryOn(hosts []string, port int) error {
	for _, host := range hosts {
		out, err := zkCli(host, port, "get "+replaceCanary)
		if err != nil {
			return fmt.Errorf("canary on %s: %w", host, err)
		}
		if !strings.Contains(out, "ok") {
			return fmt.Errorf("canary missing on %s", host)
		}
	}
	return nil
}

func reconfigServer(configured []zkServer, removed, added zkServer, port int) error {
	var host string
	for _, server := range configured {
		if server.Host == removed.Host || !hostUp(server.Host, port) {
			continue
		}
		if strings.ToLower(modeOf(server.Host, port)) == "leader" || host == "" {
			host = server.Host
		}
		if strings.ToLower(modeOf(server.Host, port)) == "leader" {
			break
		}
	}
	if host == "" {
		return fmt.Errorf("no survivor available for reconfig")
	}
	out, err := zkCli(host, port, "reconfig -members "+reconfigMembers(configured, removed, added))
	if err != nil {
		return fmt.Errorf("reconfig: %w (%s)", err, trimZK(out))
	}
	if !strings.Contains(out, added.Host) {
		return fmt.Errorf("reconfig did not publish %s: %s", added.Host, trimZK(out))
	}
	return nil
}

// reconfigMembers is the full membership after the swap. Incremental -add
// requires a plaintext client port in the server spec, and this ensemble only
// listens on secureClientPort.
func reconfigMembers(configured []zkServer, removed, added zkServer) string {
	members := make([]string, 0, len(configured))
	for _, server := range configured {
		if server.Host == removed.Host {
			server = added
		}
		members = append(members, fmt.Sprintf("server.%d=%s:%s:%s", server.ID, server.Host, server.Peer, server.Election))
	}
	return strings.Join(members, ",")
}

func zkCli(host string, port int, args string) (string, error) {
	container, err := zkContainer()
	if err != nil {
		return "", err
	}
	flags := strings.Join([]string{
		"-Dzookeeper.clientCnxnSocket=org.apache.zookeeper.ClientCnxnSocketNetty",
		"-Dzookeeper.client.secure=true",
		"-Dzookeeper.ssl.keyStore.location=/conf/certs/quorum.pem",
		"-Dzookeeper.ssl.keyStore.type=PEM",
		"-Dzookeeper.ssl.trustStore.location=/conf/certs/ca-trust.crt",
		"-Dzookeeper.ssl.trustStore.type=PEM",
		"-Dzookeeper.ssl.hostnameVerification=false",
	}, " ")
	remote := fmt.Sprintf("podman exec -e CLIENT_JVMFLAGS=%s %s zkCli.sh -server %s:%d %s",
		shQuote(flags), shQuote(container), host, port, args)
	result, err := kivewasm.NewClient().RunSSH(host, remote, "", 120)
	if err != nil {
		return "", err
	}
	out := result.Stdout + "\n" + result.Stderr
	if result.ExitCode != 0 && !zkNodeExists(out) {
		return out, fmt.Errorf("zkCli exit %d: %s", result.ExitCode, trimZK(out))
	}
	return out, nil
}

func zkContainer() (string, error) {
	raw, err := kivewasm.NewClient().GetStoreValue("kive/bucket", "bucket_id", 0)
	if err != nil {
		return "", err
	}
	bucketID := strings.TrimSpace(raw)
	if bucketID == "" {
		return "", fmt.Errorf("kive/bucket bucket_id is empty")
	}
	return bucketID + "-" + job(), nil
}

func fetch4lw(host string, port int, command string) (string, bool) {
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
	body, err := kivewasm.NewClient().TLSExchange(host, port, command, cert, key, ca, 5)
	if err != nil || body == "" {
		return "", false
	}
	return body, true
}

func parseServers(raw string) []zkServer {
	var out []zkServer
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		match := serverLine.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		id, err := strconv.Atoi(match[1])
		if err != nil {
			continue
		}
		out = append(out, zkServer{ID: id, Host: match[2], Peer: match[3], Election: match[4]})
	}
	return out
}

func answeringHosts(configured []zkServer, port int) []string {
	var out []string
	for _, server := range configured {
		if hostUp(server.Host, port) {
			out = append(out, server.Host)
		}
	}
	return out
}

func hostUp(host string, port int) bool {
	return fetchNodeStat(host, port) != nil
}

func modeOf(host string, port int) string {
	fields := fetchNodeStat(host, port)
	if fields == nil {
		return ""
	}
	return fields["Mode"]
}

func hostsOf(servers []zkServer) []string {
	out := make([]string, 0, len(servers))
	for _, server := range servers {
		out = append(out, server.Host)
	}
	return out
}

func shQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// trimZK drops zkCli's logger lines, which otherwise push the error
// ("Insufficient permission", "Arguments are not valid") out of the tail.
func trimZK(s string) string {
	var kept []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.Contains(line, "[myid:") || strings.HasPrefix(line, "WATCHER::") ||
			strings.HasPrefix(line, "WatchedEvent ") || strings.HasPrefix(line, "Connecting to ") {
			continue
		}
		kept = append(kept, line)
	}
	s = strings.Join(kept, " | ")
	if len(s) > 400 {
		return s[len(s)-400:]
	}
	return s
}
