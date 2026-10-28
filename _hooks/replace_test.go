package main

import (
	"os/exec"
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
}
