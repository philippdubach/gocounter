package app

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
	// No name is longer. Each step looks at the rest of the text, so a long one
	// full of dots would keep the processor busy.
	host = host[max(0, len(host)-253):]
	for ok := true; ok; _, host, ok = strings.Cut(host, ".") {
		if spammers[host] {
			return true
		}
	}
	return false
}
