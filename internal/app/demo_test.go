//go:build demo

package app

import (
	"net/url"
	"testing"
	"time"
)

// ui/test/demo.test.ts expects the same keys, so the demo finds its files.
func TestDemoKey(t *testing.T) {
	today := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	q := url.Values{"site": {DemoSite}, "tz": {"Europe/Zurich"}, "from": {"2026-12-13"}, "to": {"2026-12-19"}, "f.country": {"CH"}}
	same := url.Values{"site": {DemoSite}, "tz": {"America/Lima"}, "from": {"2026-12-13"}, "to": {"2026-12-19"}, "f.country": {"CH"}}
	if a, b := demoKey("/api/stats", q, today), demoKey("/api/stats", same, today); a != b {
		t.Errorf("tz changed the key: %s, %s", a, b)
	}
	for _, c := range []struct {
		path string
		q    url.Values
		want string
	}{{"/api/stats", q, "77f9a2433dc6c3f2"}, {"/api/viewer", url.Values{}, "b33e24c34489533a"}} {
		if got := demoKey(c.path, c.q, today); got != c.want {
			t.Errorf("demoKey(%s) = %s, want %s", c.path, got, c.want)
		}
	}
}
