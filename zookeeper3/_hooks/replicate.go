//go:build !public

// This is free and unencumbered software released into the public domain.
// Anyone is free to copy, modify, publish, use, and distribute this software.
// See the LICENSE file (The Unlicense).

package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"kivewasm"
)

func runReplicateCheck() int {
	if !kivewasm.IsOneShot() {
		return 0
	}
	if err := zkReplicate(); err != nil {
		fmt.Fprintf(os.Stderr, "%s replicate check failed: %v\n", job(), err)
		return 1
	}
	return 0
}

func zkReplicate() error {
	list, err := workers()
	if err != nil {
		return err
	}
	port, err := clientPort()
	if err != nil {
		return err
	}
	leader := activeLeaderIP(list, port)
	if leader == "" {
		return fmt.Errorf("no zookeeper leader")
	}
	token := strconv.FormatInt(time.Now().UnixNano(), 10)
	if _, err := zkCli(leader, port, "create /kive_replicate kive"); err != nil && !zkNodeExists(err.Error()) {
		return err
	}
	path := "/kive_replicate/" + token
	if _, err := zkCli(leader, port, "create "+path+" "+token); err != nil {
		return err
	}
	var last error
	for attempt := 0; attempt < 8; attempt++ {
		if attempt > 0 {
			zkSleep()
		}
		followers, err := zkFollowers(list, port)
		if err != nil {
			last = err
			continue
		}
		if len(followers) == 0 {
			last = fmt.Errorf("no follower")
			continue
		}
		last = zkFollowersSee(followers, port, path, token)
		if last == nil {
			logf("replicated ok replicas=%d", len(followers))
			return nil
		}
	}
	return last
}

func zkFollowers(list []string, port int) ([]string, error) {
	var followers []string
	for _, host := range list {
		raw, ok := fetchSrvr(host, port)
		if !ok {
			return nil, fmt.Errorf("%s: no srvr mode", host)
		}
		if strings.EqualFold(parseStat(raw)["Mode"], "follower") {
			followers = append(followers, host)
		}
	}
	return followers, nil
}

func zkFollowersSee(followers []string, port int, path, token string) error {
	for _, host := range followers {
		raw, ok := fetchSrvr(host, port)
		if !ok || !strings.EqualFold(parseStat(raw)["Mode"], "follower") {
			return fmt.Errorf("%s is not a follower", host)
		}
		out, err := zkCli(host, port, "get "+path)
		if err != nil || !zkDataLine(out, token) {
			return fmt.Errorf("znode missing on %s", host)
		}
	}
	return nil
}

func zkDataLine(out, token string) bool {
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) == token {
			return true
		}
	}
	return false
}

func zkSleep() {
	host := strings.TrimSpace(kivewasm.AllocationIP())
	if host == "" {
		return
	}
	_, _ = kivewasm.NewClient().RunSSH(host, "sleep 2", "", 10)
}
