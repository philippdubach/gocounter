package app

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// What a slot does in each state, step by step.
func TestSlotStates(t *testing.T) {
	first, second := newSiteIndex("example.com"), newSiteIndex("example.com")
	var stopped int
	build := func(x *siteIndex) func(*siteSlot) {
		return func(slot *siteSlot) { slot.begin(&indexBuild{x, make(chan struct{}), func() { stopped++ }}) }
	}
	done := func(slot *siteSlot) { slot.finish(true) }
	failed := func(slot *siteSlot) { slot.finish(false) }
	overflow, drop := (*siteSlot).overflow, (*siteSlot).drop
	for name, c := range map[string]struct {
		steps   []func(*siteSlot)
		state   slotState
		index   *siteIndex
		stopped int
	}{
		"built":                    {[]func(*siteSlot){build(first), done}, slotReady, first, 0},
		"a build at a time":        {[]func(*siteSlot){build(first), build(second), done}, slotReady, first, 0},
		"failed":                   {[]func(*siteSlot){build(first), failed}, slotNone, nil, 0},
		"answers while renewing":   {[]func(*siteSlot){build(first), done, build(second)}, slotRenewing, first, 0},
		"renewed":                  {[]func(*siteSlot){build(first), done, build(second), done}, slotReady, second, 0},
		"not renewed":              {[]func(*siteSlot){build(first), done, build(second), failed}, slotReady, first, 0},
		"too many wait":            {[]func(*siteSlot){build(first), done, overflow}, slotNone, nil, 0},
		"too many while renewing":  {[]func(*siteSlot){build(first), done, build(second), overflow}, slotBuilding, nil, 0},
		"dropped":                  {[]func(*siteSlot){build(first), done, drop}, slotGone, nil, 0},
		"dropped while building":   {[]func(*siteSlot){build(first), drop, done}, slotGone, nil, 1},
		"dropped while renewing":   {[]func(*siteSlot){build(first), done, build(second), drop, done}, slotGone, nil, 1},
		"gone for good":            {[]func(*siteSlot){drop, build(first), done, overflow}, slotGone, nil, 0},
		"nothing to end or let go": {[]func(*siteSlot){done, overflow}, slotNone, nil, 0},
	} {
		stopped = 0
		slot := &siteSlot{state: slotNone}
		for _, step := range c.steps {
			step(slot)
			if (slot.index != nil) != (slot.state == slotReady || slot.state == slotRenewing) {
				t.Errorf("%s: %s, with an index: %v", name, slot.state, slot.index != nil)
			}
			if (slot.build != nil) != (slot.state == slotBuilding || slot.state == slotRenewing) {
				t.Errorf("%s: %s, with a build: %v", name, slot.state, slot.build != nil)
			}
		}
		if slot.state != c.state || slot.index != c.index || stopped != c.stopped {
			t.Errorf("%s: %s, want %s; builds stopped: %d, want %d", name, slot.state, c.state, stopped, c.stopped)
		}
	}
}

// docs/state-machines.md has every state that a type of the server names. The
// dashboard has the same test in ui/test/machines.test.ts.
func TestStatesAreDocumented(t *testing.T) {
	docs, err := os.ReadFile("../../docs/state-machines.md")
	if err != nil {
		t.Fatal(err)
	}
	for file, kind := range map[string]string{"store.go": "storeState", "space.go": "spaceState", "index.go": "slotState", "mail.go": "mailState"} {
		code, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var section string
		for _, s := range regexp.MustCompile(`(?m)^### `).Split(string(docs), -1) {
			if strings.Contains(strings.SplitN(s, "\n", 2)[0], "internal/app/"+file) {
				section = s
			}
		}
		states := regexp.MustCompile(`(?m)^\t\w+\s+`+kind+`\s*= "(\w+)"`).FindAllStringSubmatch(string(code), -1)
		if len(states) < 3 {
			t.Errorf("%s: found %d states of %s", file, len(states), kind)
		}
		for _, m := range states {
			if !regexp.MustCompile(`\b` + m[1] + `\b`).MatchString(section) {
				t.Errorf("docs/state-machines.md does not name %q of %s", m[1], kind)
			}
		}
	}
}
