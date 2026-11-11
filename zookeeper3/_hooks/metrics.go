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

	"kivewasm"
)

func expositionHasSample(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		return true
	}
	return false
}

func metricName(line string) string {
	if i := strings.IndexAny(line, " {"); i >= 0 {
		return line[:i]
	}
	return line
}

func metricPresent(body, name string) bool {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) > 0 && metricName(fields[0]) == name {
			return true
		}
	}
	return false
}

func getExposition(rawURL string, headers map[string]string, tls *kivewasm.HTTPProxyTLS) (string, error) {
	res, err := kivewasm.NewClient().HTTPRequest("GET", rawURL, headers, "", 10, tls)
	if err != nil {
		return "", fmt.Errorf("%s: %w", rawURL, err)
	}
	if res == nil {
		return "", fmt.Errorf("%s: empty response", rawURL)
	}
	if res.StatusCode != 200 {
		msg := strings.TrimSpace(res.Error)
		if msg == "" {
			msg = fmt.Sprintf("status %d", res.StatusCode)
		}
		return "", fmt.Errorf("%s: %s", rawURL, msg)
	}
	return res.Body, nil
}

func requireMetric(rawURL, name string, headers map[string]string, tls *kivewasm.HTTPProxyTLS) error {
	body, err := getExposition(rawURL, headers, tls)
	if err != nil {
		return err
	}
	if !metricPresent(body, name) {
		return fmt.Errorf("%s: %s is missing", rawURL, name)
	}
	return nil
}

func catalogListenPort(kind string) (int, error) {
	raw, err := kv("kive/bucket", job()+"_port_"+kind)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(strings.TrimSpace(raw))
}

func runMetricsCheck() int {
	list, err := workers()
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s metrics: %v\n", job(), err)
		return 1
	}
	if len(list) == 0 {
		fmt.Fprintf(os.Stderr, "%s metrics: no workers\n", job())
		return 1
	}
	port, err := catalogListenPort("metrics")
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s metrics: %v\n", job(), err)
		return 1
	}
	for _, host := range list {
		rawURL := fmt.Sprintf("http://%s:%d/metrics", host, port)
		if err := requireMetric(rawURL, "avg_latency", nil, nil); err != nil {
			fmt.Fprintf(os.Stderr, "%s metrics: %v\n", job(), err)
			return 1
		}
	}
	logf("metrics ok")
	return 0
}
