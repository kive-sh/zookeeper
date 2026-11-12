package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestReconfigMembersSwapsRemovedHost(t *testing.T) {
	configured := parseServers("server.1=192.168.1.72:30105:30106:participant\n" +
		"server.2=192.168.1.164:30105:30106:participant\n" +
		"server.3=192.168.1.161:30105:30106:participant\nversion=100000000\n")
	removed, added, err := membershipDiff(configured, []string{"192.168.1.72", "192.168.1.164", "192.168.1.215"})
	if err != nil {
		t.Fatal(err)
	}
	got := reconfigMembers(configured, removed, added)
	want := "server.1=192.168.1.72:30105:30106,server.2=192.168.1.164:30105:30106,server.3=192.168.1.215:30105:30106"
	if got != want {
		t.Fatalf("members\n got %s\nwant %s", got, want)
	}
}

func TestJoinMembersAddsServers(t *testing.T) {
	configured := parseServers("server.1=192.168.1.72:30105:30106:participant\n" +
		"server.2=192.168.1.164:30105:30106:participant\n" +
		"server.3=192.168.1.161:30105:30106:participant\n")
	catalog := []string{"192.168.1.72", "192.168.1.164", "192.168.1.161", "192.168.1.200", "192.168.1.201"}
	spec, added, removed, err := joinMembers(configured, catalog)
	if err != nil || removed != 0 {
		t.Fatalf("spec=%s added=%v removed=%d err=%v", spec, added, removed, err)
	}
	want := "server.1=192.168.1.72:30105:30106,server.2=192.168.1.164:30105:30106,server.3=192.168.1.161:30105:30106,server.4=192.168.1.200:30105:30106,server.5=192.168.1.201:30105:30106"
	if spec != want || len(added) != 2 || added[0] != "192.168.1.200" || added[1] != "192.168.1.201" {
		t.Fatalf("spec=%s added=%v", spec, added)
	}
	_, _, removed, err = joinMembers(configured, []string{"192.168.1.72", "192.168.1.164"})
	if err != nil || removed != 1 {
		t.Fatalf("removed=%d err=%v", removed, err)
	}
	_, added, removed, err = joinMembers(configured, []string{"192.168.1.164", "192.168.1.72", "192.168.1.161"})
	if err != nil || removed != 0 || len(added) != 0 {
		t.Fatalf("reorder is not a membership change added=%v removed=%d err=%v", added, removed, err)
	}
}

func TestJoinMembersKeepsIDsAfterReplace(t *testing.T) {
	configured := parseServers("server.1=192.168.1.72:30105:30106:participant\n" +
		"server.2=192.168.1.164:30105:30106:participant\n" +
		"server.3=192.168.1.102:30105:30106:participant\n" +
		"server.4=192.168.1.215:30105:30106:participant\n" +
		"server.5=192.168.1.195:30105:30106:participant\n")
	catalog := []string{"192.168.1.72", "192.168.1.164", "192.168.1.215", "192.168.1.195", "192.168.1.102", "192.168.1.200"}
	spec, added, removed, err := joinMembers(configured, catalog)
	if err != nil || removed != 0 || len(added) != 1 || added[0] != "192.168.1.200" {
		t.Fatalf("spec=%s added=%v removed=%d err=%v", spec, added, removed, err)
	}
	if !strings.Contains(spec, "server.3=192.168.1.102:30105:30106") || !strings.Contains(spec, "server.6=192.168.1.200:30105:30106") {
		t.Fatalf("spec=%s", spec)
	}
	id, err := serverID(spec, "192.168.1.102")
	if err != nil || id != 3 {
		t.Fatalf("id=%d err=%v", id, err)
	}
}

func TestLeaveMembersDropsServers(t *testing.T) {
	configured := parseServers("server.1=192.168.1.72:30105:30106:participant\n" +
		"server.2=192.168.1.164:30105:30106:participant\n" +
		"server.3=192.168.1.161:30105:30106:participant\n" +
		"server.4=192.168.1.215:30105:30106:participant\n" +
		"server.5=192.168.1.195:30105:30106:participant\n")
	catalog := []string{"192.168.1.72", "192.168.1.164", "192.168.1.161"}
	spec, left, err := leaveMembers(configured, catalog)
	if err != nil {
		t.Fatal(err)
	}
	want := "server.1=192.168.1.72:30105:30106,server.2=192.168.1.164:30105:30106,server.3=192.168.1.161:30105:30106"
	if spec != want || len(left) != 2 || left[0] != "192.168.1.215" || left[1] != "192.168.1.195" {
		t.Fatalf("spec=%s left=%v", spec, left)
	}
	spec, left, err = leaveMembers(configured[:3], catalog)
	if err != nil || spec != "" || len(left) != 0 {
		t.Fatalf("matching catalog spec=%s left=%v err=%v", spec, left, err)
	}
	spec, left, err = leaveMembers(configured[:3], []string{"192.168.1.72", "192.168.1.164", "192.168.1.161", "192.168.1.200"})
	if err != nil || spec != "" || len(left) != 0 {
		t.Fatalf("join is not a leave spec=%s left=%v err=%v", spec, left, err)
	}
}

func TestTrimZKKeepsCliError(t *testing.T) {
	out := "Connecting to 192.168.1.164:30104\n" +
		"Insufficient permission : \n\n" +
		"2026-10-28 17:08:44,901 [myid:192.168.1.164:30104] - INFO  [main-SendThread:o.a.z.ClientCnxn@1438] - Session establishment complete\n" +
		"WATCHER::\nWatchedEvent state:SyncConnected type:None path:null zxid: -1\n" +
		"2026-10-28 17:08:44,950 [myid:] - ERROR [main:o.a.z.u.ServiceUtils@48] - Exiting JVM with code 1\n"
	if got := trimZK(out); !strings.Contains(got, "Insufficient permission") || strings.Contains(got, "myid") {
		t.Fatalf("trimZK = %q", got)
	}
}

func TestZkNodeExistsAcceptsZooKeeper39Message(t *testing.T) {
	if !zkNodeExists("Node already exists: /kive_replace_canary") {
		t.Fatal("3.9 Node already exists should be treated as present")
	}
	if !zkNodeExists("NodeExists") {
		t.Fatal("legacy NodeExists should still match")
	}
	if zkNodeExists("KeeperErrorCode = NoNode") {
		t.Fatal("missing node is not exists")
	}
}

func TestSpareEmptyCommandParsesUnderTimeout(t *testing.T) {
	cmd := spareEmptyCommand("/opt/kive/1kps4j/jobs/zookeeper/data")
	wrapped := "sudo -E timeout 30 " + cmd
	out, err := exec.Command("bash", "-n", "-c", wrapped).CombinedOutput()
	if err != nil {
		t.Fatalf("bash -n: %v\n%s\n%s", err, out, wrapped)
	}
	seed := seedIdentityCommand("/opt/kive/1kps4j/jobs/zookeeper/data", 3, "server.3=192.168.1.102:30106:30105\n")
	wrapped = "sudo -E timeout 30 " + seed
	out, err = exec.Command("bash", "-n", "-c", wrapped).CombinedOutput()
	if err != nil {
		t.Fatalf("seed bash -n: %v\n%s\n%s", err, out, wrapped)
	}
	if !strings.Contains(seed, "/data/data/myid") {
		t.Fatalf("seed must write myid under dataDir ./data/data: %s", seed)
	}
}

func TestSpareEmptyCommandAllowsSeededIdentity(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data")
	run := func() string {
		out, _ := exec.Command("bash", "-c", spareEmptyCommand(dir)).CombinedOutput()
		return string(out)
	}
	if got := run(); strings.Contains(got, "not-empty") {
		t.Fatalf("missing dir reported %q", got)
	}
	for _, d := range []string{"data/version-2", "logs/version-2"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"zoo.cfg.dynamic", "myid", "data/myid"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte("3\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := run(); strings.Contains(got, "not-empty") {
		t.Fatalf("seeded identity reported %q", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "data/version-2/snapshot.1"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := run(); !strings.Contains(got, "not-empty") {
		t.Fatalf("snapshot not detected, got %q", got)
	}
}
