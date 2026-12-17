package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPackFields(t *testing.T) {
	many := map[string]string{}
	for i := range 30 {
		many[fmt.Sprint("f", i)] = "x"
	}
	for _, c := range []struct {
		sent map[string]string
		want string
	}{
		{nil, ""},
		{map[string]string{"Author": " Ann ", "topic": "SQL|Go||Go"}, "author=Ann&topic=Go&topic=SQL"},
		{map[string]string{"": "x", "empty": "", "a=b&c": "50% & more"}, "a%3Db%26c=50%25+%26+more"},
		{map[string]string{"long": strings.Repeat("é", 200)}, "long=" + strings.Repeat("%C3%A9", 100)},
	} {
		got := sentFields(c.sent)
		if got != c.want {
			t.Errorf("%v: %s, want %s", c.sent, got, c.want)
		}
		if again, err := exportedFields(got); again != got || err != nil {
			t.Errorf("%s came back as %s, %v", got, again, err)
		}
	}
	if n := strings.Count(sentFields(many), "="); n != maxFields {
		t.Errorf("%d fields", n)
	}
	if _, err := exportedFields("author=%zz"); err == nil {
		t.Error("broken fields accepted")
	}
}

// All ways to send fields, what the dashboard says about them, and an export.
func TestFields(t *testing.T) {
	s, in, srv := collector(t)
	send := func(n int, kind, fields string) {
		t.Helper()
		body := fmt.Sprintf(`{"k":%q,"n":%q,"s":"example.com","v":"aaaaaaaaaaaaaa%02d","p":"/%d","f":%s}`, strings.Fields(kind)[0], strings.Join(strings.Fields(kind)[1:], ""), n, n, fields)
		if c := post(t, srv, fmt.Sprintf("1.1.1.%d", n), "", body); c != http.StatusAccepted {
			t.Fatal(c, body)
		}
	}
	send(1, "view", `{"author":"Ann","topic":"Go|SQL"}`)
	send(1, "event signup", `{"author":"Ann","topic":"Go|SQL"}`)
	send(2, "view", `{"author":"Bo & Co","topic":"Go"}`)
	send(3, "view", `{}`)
	post(t, srv, "1.1.1.1", "", `{"k":"engage","s":"example.com","v":"aaaaaaaaaaaaaa01","d":30,"y":95}`)
	if c := post(t, srv, "1.1.1.1", "", `{"k":"view","s":"example.com","v":"aaaaaaaaaaaaaa09","p":"/","f":["x"]}`); c != 400 {
		t.Errorf("a list of fields: %d", c)
	}
	r, _ := http.NewRequest("GET", srv.URL+"/pixel.gif?site=example.com&path=/p&field.author=Ann&field.topic=Maps%7CGo", nil)
	r.Header.Set("User-Agent", firefox)
	if resp, err := http.DefaultClient.Do(r); err != nil || resp.StatusCode != 200 {
		t.Fatal(resp, err)
	}
	r, _ = http.NewRequest("POST", srv.URL+"/api/hits", strings.NewReader(`{"site":"example.com","hits":[{"path":"/x","visitor":"7","fields":{"author":"Cy"}}]}`))
	r.Header.Set("Authorization", "Bearer "+in.apiKey)
	if resp, err := http.DefaultClient.Do(r); err != nil || resp.StatusCode != 200 {
		t.Fatal(resp, err)
	}

	check := func(s *Store) {
		t.Helper()
		st := stats(t, s, nil)
		for value, want := range map[string]int{"author Ann": 2, "author Bo & Co": 1, "author Cy": 1, "topic Go": 3, "topic SQL": 1, "topic Maps": 1} {
			name, value, _ := strings.Cut(value, " ")
			if r := row(st, "field."+name, value); r.Visitors != want {
				t.Errorf("%s %s: %+v, want %d", name, value, r, want)
			}
		}
		if r := row(st, "field.author", "Ann"); r.Seconds == nil || *r.Seconds != 30 || *r.Finished != 1 {
			t.Errorf("reading of Ann: %+v", r)
		}
		st = stats(t, s, map[string]string{"field.author": "Ann", "field.topic": "SQL"})
		if st.Totals.Visitors != 1 || st.Totals.Views != 1 || row(st, "event", "signup").Visitors != 1 || len(st.Breakdowns["field.topic"]) != 2 {
			t.Errorf("only Ann on SQL: %+v %+v", st.Totals, st.Breakdowns)
		}
	}
	check(s)
	other, _ := testServer(t)
	if _, err := other.Restore("example.com", strings.NewReader(export(t, s, "example.com")), false); err != nil {
		t.Fatal(err)
	}
	check(other)
}

// Anyone can send names, so the dashboard shows only the most used.
func TestManyFields(t *testing.T) {
	s, _ := testServer(t)
	now := time.Now().UTC().Add(-time.Second)
	for i := range maxNames + 5 {
		for v := range 1 + i%3 {
			add(t, s, Event{TS: now.Add(time.Duration(i*10+v) * time.Microsecond), Visitor: int64(i*10 + v), Path: "/", Fields: fmt.Sprintf("f%02d=x", i)})
		}
	}
	n := 0
	for name := range stats(t, s, nil).Breakdowns {
		if strings.HasPrefix(name, fieldFilter) {
			n++
		}
	}
	if n != maxNames {
		t.Errorf("%d fields, want %d", n, maxNames)
	}
}
