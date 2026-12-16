package main

import (
	_ "embed"
	"strings"
)

//go:embed spammers.txt
var spammersFile string

var spammers = func() map[string]bool {
	m := map[string]bool{}
	for line := range strings.Lines(spammersFile) {
		if line = strings.TrimSpace(line); line != "" && line[0] != '#' {
			m[line] = true
		}
	}
	return m
}()

// isSpam reports whether host, or a domain it belongs to, is on the list.
func isSpam(host string) bool {
	for ok := true; ok; _, host, ok = strings.Cut(host, ".") {
		if spammers[host] {
			return true
		}
	}
	return false
}
