package main

import "testing"

func TestZkDataLine(t *testing.T) {
	out := "Connecting to 10.0.0.2\nNode does not exist: /kive_replicate/123\n"
	if zkDataLine(out, "123") {
		t.Fatal("path mention is not the znode data")
	}
	if !zkDataLine("WATCHER::\n123\ncZxid = 0x1\n", "123") {
		t.Fatal("expected data line")
	}
}
