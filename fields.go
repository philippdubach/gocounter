package main

import (
	"cmp"
	"errors"
	"net/url"
	"slices"
	"strings"
)

// Fields are what the owner says about a page or its reader, such as its author
// or whether someone is signed in. Each has a name and one or more values. A hit
// has them in one text, encoded like a query: author=Ann&topic=Go&topic=SQL.
// The database and the index only compare these pairs, and never decode them.

const (
	fieldFilter = "field." // Before the name, in filters and breakdowns.
	maxFields   = 20       // Pairs of one hit.
	maxNames    = 12       // Fields a dashboard view has; more are left out.
)

type field struct{ name, value string }

func (f field) String() string { return url.QueryEscape(f.name) + "=" + url.QueryEscape(f.value) }

// newField cleans both parts. Names are in lower case, as HTML has attributes.
func newField(name, value string) field {
	return field{strings.ToLower(clip(name, 50)), clip(value, 200)}
}

func packFields(list []field) string {
	var pairs []string
	for _, f := range list {
		if f = newField(f.name, f.value); f.name != "" && f.value != "" {
			pairs = append(pairs, f.String())
		}
	}
	slices.Sort(pairs)
	pairs = slices.Compact(pairs)
	return strings.Join(pairs[:min(len(pairs), maxFields)], "&")
}

// sentFields packs what a site sent, where | separates several values.
func sentFields(sent map[string]string) string {
	var list []field
	for name, values := range sent {
		for value := range strings.SplitSeq(values, "|") {
			list = append(list, field{name, value})
		}
	}
	return packFields(list)
}

// exportedFields checks the fields of an export, which someone may have edited.
func exportedFields(s string) (string, error) {
	q, err := url.ParseQuery(s)
	if err != nil {
		return "", errors.New("fields must look like author=Ann&topic=Go")
	}
	var list []field
	for name, values := range q {
		for _, value := range values {
			list = append(list, field{name, value})
		}
	}
	return packFields(list), nil
}

func parsePair(pair string) field {
	name, value, _ := strings.Cut(pair, "=")
	name, _ = url.QueryUnescape(name)
	value, _ = url.QueryUnescape(value)
	return field{name, value}
}

// filteredPair returns the pair that a filter such as field.author asks for.
func filteredPair(filter, value string) (pair string, ok bool) {
	name, ok := strings.CutPrefix(filter, fieldFilter)
	return field{name, value}.String(), ok
}

// putFields adds a breakdown for each field, from rows whose values are pairs.
// Of very many fields, those with the most visitors stay.
func (st *Stats) putFields(rows []Row) {
	byName, visitors := map[string][]Row{}, map[string]int{}
	for _, r := range rows {
		f := parsePair(r.Value)
		r.Value = f.value
		byName[f.name] = append(byName[f.name], r)
		visitors[f.name] += r.Visitors
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(visitors[b], visitors[a]), strings.Compare(a, b))
	})
	for _, name := range names[:min(len(names), maxNames)] {
		list := byName[name]
		slices.SortFunc(list, func(a, b Row) int {
			return cmp.Or(cmp.Compare(b.Visitors, a.Visitors), strings.Compare(a.Value, b.Value))
		})
		st.Breakdowns[fieldFilter+name] = list[:min(len(list), rowLimit(name))]
	}
}
