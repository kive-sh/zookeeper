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

// store.go reads the job catalog, worker layout, and client port.

func job() string { return kivewasm.JobName() }

func logf(format string, args ...any) {
	fmt.Printf("[%s] %s\n", job(), fmt.Sprintf(format, args...))
}

func kv(namespace, key string) (string, error) {
	return kivewasm.NewClient().GetStoreValue(namespace, key, 0)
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

func assertLayout(list []string) ([]string, error) {
	if list == nil {
		var err error
		list, err = workers()
		if err != nil {
			return nil, err
		}
	}
	switch len(list) {
	case 1, 3, 5:
		return list, nil
	default:
		return nil, fmt.Errorf("%s allows 1, 3, or 5 workers, got %d", job(), len(list))
	}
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
