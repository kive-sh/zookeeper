package main

import (
	"os/exec"
	"testing"
)

func TestSpareEmptyCommandParsesUnderTimeout(t *testing.T) {
	cmd := spareEmptyCommand("/opt/kive/1kps4j/jobs/zookeeper/data")
	wrapped := "sudo -E timeout 30 " + cmd
	out, err := exec.Command("bash", "-n", "-c", wrapped).CombinedOutput()
	if err != nil {
		t.Fatalf("bash -n: %v\n%s\n%s", err, out, wrapped)
	}
}
