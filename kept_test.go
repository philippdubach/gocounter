package main

import (
	"context"
	"fmt"
	"sync"
	"testing"
)

// What is kept in memory must never outlive a change.
func TestKept(t *testing.T) {
	s, _ := testServer(t)
	ctx, site := t.Context(), "example.com"
	goals := func() []Goal {
		t.Helper()
		list, err := s.Goals(ctx, site)
		if err != nil {
			t.Fatal(err)
		}
		return list
	}
	if goals() == nil || len(goals()) != 0 {
		t.Fatal("want an empty list, which JSON shows as []")
	}
	if err := s.SaveGoal(ctx, site, Goal{Name: "Home", Kind: goalPage, Pattern: "/"}); err != nil {
		t.Fatal(err)
	}
	list := goals()
	if len(list) != 1 {
		t.Fatalf("%d goals after saving one", len(list))
	}
	list[0].Visitors = 7 // As a view does.
	if goals()[0].Visitors != 0 {
		t.Error("one view's numbers show up in the next")
	}
	list[0].Name = "Start"
	if err := s.SaveGoal(ctx, site, list[0]); err != nil || goals()[0].Name != "Start" {
		t.Errorf("renamed goal: %v, %v", goals(), err)
	}

	notes := func(from, to string) int {
		t.Helper()
		list, err := s.Notes(ctx, site, from, to)
		if err != nil || list == nil {
			t.Fatal(list, err)
		}
		return len(list)
	}
	notes("2026-01-01", "2026-12-31")
	for _, day := range []string{"2026-03-01", "2026-03-31", "2026-04-01"} {
		if err := s.SaveNote(ctx, site, Note{Day: day, Text: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if n := notes("2026-03-01", "2026-03-31"); n != 2 {
		t.Errorf("%d notes in March, want 2 with the first and last day", n)
	}

	for _, name := range []string{"Zurich", "Zürich"} {
		if err := s.NameRegion("CH-ZH", name); err != nil {
			t.Fatal(err)
		}
		if names, err := s.regionNames(ctx); err != nil || names["CH-ZH"] != name {
			t.Errorf("region is called %q, %v", names["CH-ZH"], err)
		}
	}
	for _, value := range []string{"", "a", "b"} {
		if value != "" {
			if err := s.SetMeta("k", value); err != nil {
				t.Fatal(err)
			}
		}
		if got, err := s.Meta("k"); err != nil || got != value {
			t.Errorf("meta is %q, %v; want %q", got, err, value)
		}
	}

	// A view that was cancelled leaves nothing wrong behind.
	s.kept.forget()
	gone, cancel := context.WithCancel(ctx)
	cancel()
	s.Goals(gone, site)
	if len(goals()) != 1 {
		t.Error("the goal is gone after a cancelled view")
	}

	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for n := range 30 {
				want := fmt.Sprint(n)
				if err := s.SetMeta(fmt.Sprint("m", i), want); err != nil {
					t.Error(err)
				}
				if got, _ := s.Meta(fmt.Sprint("m", i)); got != want {
					t.Errorf("read %q after saving %q", got, want)
				}
			}
		})
	}
	wg.Wait()
}
