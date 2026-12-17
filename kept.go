package main

import (
	"context"
	"slices"
	"sync"
)

// kept holds what every view needs and only few requests change: goals, notes,
// settings and the names of regions. Asking the database for them took longer than
// counting the hits of most sites.
//
// Whoever changes one of these tables calls forget afterwards. A reader holds mu
// from before it asks until it has kept the answer, so an answer from before a
// change is never kept past it.
type kept struct {
	mu      sync.Mutex
	goals   map[string][]Goal // By site.
	notes   map[string][]Note // By site, in order of their days.
	regions map[string]string // Names by code.
	meta    map[string]string // "" for those never saved.
}

func (k *kept) forget() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.goals, k.notes, k.regions, k.meta = nil, nil, nil, nil
}

// Goals returns a copy, because the numbers are filled in.
func (s *Store) Goals(ctx context.Context, site string) ([]Goal, error) {
	s.kept.mu.Lock()
	defer s.kept.mu.Unlock()
	list, ok := s.kept.goals[site]
	if !ok {
		var err error
		if list, err = s.readGoals(ctx, site); err != nil {
			return nil, err
		}
		if s.kept.goals == nil {
			s.kept.goals = map[string][]Goal{}
		}
		s.kept.goals[site] = list
	}
	return slices.Clone(list), nil
}

// Notes returns those between two days, both included.
func (s *Store) Notes(ctx context.Context, site, from, to string) ([]Note, error) {
	s.kept.mu.Lock()
	defer s.kept.mu.Unlock()
	list, ok := s.kept.notes[site]
	if !ok {
		var err error
		if list, err = s.readNotes(ctx, site); err != nil {
			return nil, err
		}
		if s.kept.notes == nil {
			s.kept.notes = map[string][]Note{}
		}
		s.kept.notes[site] = list
	}
	out := []Note{}
	for _, n := range list {
		if n.Day >= from && n.Day <= to {
			out = append(out, n)
		}
	}
	return out, nil
}

// Meta returns a saved value, or "" if there is none.
func (s *Store) Meta(key string) (string, error) {
	s.kept.mu.Lock()
	defer s.kept.mu.Unlock()
	value, ok := s.kept.meta[key]
	if !ok {
		var err error
		if value, err = s.readMeta(key); err != nil {
			return "", err
		}
		if s.kept.meta == nil {
			s.kept.meta = map[string]string{}
		}
		s.kept.meta[key] = value
	}
	return value, nil
}

// regionNames returns the names of all regions by their code, to read only.
func (s *Store) regionNames(ctx context.Context) (map[string]string, error) {
	s.kept.mu.Lock()
	defer s.kept.mu.Unlock()
	if s.kept.regions == nil {
		rows, err := s.db.QueryContext(ctx, `select code, name from regions`)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		names := map[string]string{}
		for rows.Next() {
			var code, name string
			if err := rows.Scan(&code, &name); err != nil {
				return nil, err
			}
			names[code] = name
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		s.kept.regions = names
	}
	return s.kept.regions, nil
}
