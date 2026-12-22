package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log/slog"
	"math"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"net/url"
	"slices"
	"strings"
	texttemplate "text/template"
	"time"
)

// GoCounter sends two kinds of mail, both only to -mail-to: a report of the last
// week, on Monday morning, and an alert when far more people come than usual.

type Mailer struct {
	server  *url.URL // smtp://user:password@host:587, or smtps:// for port 465.
	from    *mail.Address
	to      []*mail.Address
	link    string // Address of the dashboard; may be empty.
	loc     *time.Location
	weekly  bool
	alerts  bool
	retryAt map[string]time.Time // Mails that failed, and when to try them again.
}

const (
	reportHour = 8 // On Monday, in the zone of -mail-tz.
	mailEvery  = 5 * time.Minute
	alertPause = 12 * time.Hour // Between two alerts about one site.
	alertLeast = 20             // Visitors within an hour. Fewer are no news.
	alertTimes = 5              // This many times as many as usual.
)

// mailFlags adds the flags about mail. Call the result after they are parsed; it
// returns nil if there is nobody to write to.
func mailFlags(fl *flag.FlagSet) func(server string) (*Mailer, error) {
	to := fl.String("mail-to", "", "comma-separated addresses that get mail; needs GOCOUNTER_SMTP, such as smtp://user:password@mail.example.com:587")
	from := fl.String("mail-from", "", "address the mail comes from; without it, the first of -mail-to")
	link := fl.String("mail-link", "", "address of this dashboard, for links in the mail, such as https://stats.example.com")
	zone := fl.String("mail-tz", "Local", "time zone of the weekly report, such as Europe/Zurich")
	kinds := fl.String("mail", "weekly,alerts", "what to send: weekly, alerts or both")
	return func(server string) (*Mailer, error) {
		if *to == "" {
			return nil, nil
		}
		m := &Mailer{link: strings.TrimSuffix(*link, "/"), retryAt: map[string]time.Time{}}
		var err error
		if m.to, err = mail.ParseAddressList(*to); err != nil {
			return nil, fmt.Errorf("-mail-to: %w", err)
		}
		m.from = m.to[0]
		if *from != "" {
			if m.from, err = mail.ParseAddress(*from); err != nil {
				return nil, fmt.Errorf("-mail-from: %w", err)
			}
		}
		if m.loc, err = time.LoadLocation(*zone); err != nil {
			return nil, fmt.Errorf("-mail-tz: %w", err)
		}
		for _, k := range splitList(*kinds) {
			switch k {
			case "weekly":
				m.weekly = true
			case "alerts":
				m.alerts = true
			default:
				return nil, fmt.Errorf("-mail knows weekly and alerts, not %q", k)
			}
		}
		// The address holds a password, so errors must not repeat it.
		if m.server, err = url.Parse(server); err != nil || m.server.Hostname() == "" || m.server.Scheme != "smtp" && m.server.Scheme != "smtps" {
			return nil, errors.New("-mail-to needs GOCOUNTER_SMTP, such as smtp://user:password@mail.example.com:587")
		}
		return m, nil
	}
}

// mailState is where one kind of mail about one site stands. After a failure it
// stays due, and try waits an hour.
type mailState string

const (
	mailWaiting mailState = "waiting" // Nothing to tell yet.
	mailDue     mailState = "due"
	mailSent    mailState = "sent" // Until the next week, or for alertPause.
)

// weeklyState also returns the Monday after the week to report. sent is the last
// one a report went out for. now is in the zone of -mail-tz.
func weeklyState(now time.Time, sent string) (mailState, time.Time) {
	monday := time.Date(now.Year(), now.Month(), now.Day()-(int(now.Weekday())+6)%7, 0, 0, 0, 0, now.Location())
	switch {
	case now.Before(time.Date(monday.Year(), monday.Month(), monday.Day(), reportHour, 0, 0, 0, now.Location())):
		return mailWaiting, monday
	case sent >= monday.Format(time.DateOnly):
		return mailSent, monday
	}
	return mailDue, monday
}

func alertState(now, sent time.Time, came, usual int) mailState {
	switch {
	case now.Sub(sent) < alertPause:
		return mailSent
	case came < max(alertLeast, alertTimes*usual):
		return mailWaiting
	}
	return mailDue
}

func (m *Mailer) run(ctx context.Context, s *Store, sites []string) {
	for {
		for _, site := range sites {
			if m.weekly {
				m.try(ctx, "weekly "+site, func() error { return m.report(ctx, s, site, time.Now()) })
			}
			if m.alerts {
				m.try(ctx, "alert "+site, func() error { return m.alert(ctx, s, site, time.Now()) })
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(mailEvery):
		}
	}
}

func (m *Mailer) try(ctx context.Context, what string, fn func() error) {
	if time.Now().Before(m.retryAt[what]) {
		return
	}
	if err := fn(); err != nil && ctx.Err() == nil {
		slog.Error("mail", "what", what, "err", err, "again", "in an hour")
		m.retryAt[what] = time.Now().Add(time.Hour)
	}
}

// report sends the report of the last whole week, unless it was sent before. A
// server that was off on Monday sends it later.
func (m *Mailer) report(ctx context.Context, s *Store, site string, now time.Time) error {
	key := "mailed weekly " + site
	sent, err := s.Meta(key)
	if err != nil {
		return err
	}
	state, monday := weeklyState(now.In(m.loc), sent)
	if state != mailDue {
		return nil
	}
	start := monday.AddDate(0, 0, -7)
	st, err := s.Stats(ctx, Query{Site: site, Loc: m.loc, PrevStart: start.AddDate(0, 0, -7), PrevEnd: start, Start: start, End: monday, FullEnd: monday})
	if err != nil {
		return err
	}
	if st.HasData {
		last := monday.AddDate(0, 0, -1)
		letter := letterOf(site, st)
		letter.Subject = fmt.Sprintf("%s: %s last week", site, people(st.Totals.Visitors))
		letter.Intro = fmt.Sprintf("%s came to %s from %s to %s%s.", people(st.Totals.Visitors), site,
			start.Format("2 January"), last.Format("2 January"), compared(st.Totals.Visitors, st.Previous.Visitors, "the week before"))
		letter.Link = m.linkTo(site, start, last)
		if err := m.send(ctx, letter); err != nil {
			return err
		}
		slog.Info("mailed the weekly report", "site", site, "week", start.Format(time.DateOnly))
	}
	return s.SetMeta(key, monday.Format(time.DateOnly))
}

// alert sends a mail if many more people came within the last hour than usually
// do at this time of day.
func (m *Mailer) alert(ctx context.Context, s *Store, site string, now time.Time) error {
	now = now.UTC()
	key := "mailed alert " + site
	last, err := s.Meta(key)
	if err != nil {
		return err
	}
	sent, _ := time.Parse(time.RFC3339, last) // Long ago, if there was none.
	came, usual, err := s.LastHour(ctx, site, now)
	if err != nil || alertState(now, sent, came, usual) != mailDue {
		return err
	}
	st, err := s.Stats(ctx, Query{Site: site, Loc: m.loc, PrevStart: now.Add(-2 * time.Hour), PrevEnd: now.Add(-time.Hour),
		Start: now.Add(-time.Hour), End: now, FullEnd: now})
	if err != nil {
		return err
	}
	letter := letterOf(site, st)
	letter.Subject = fmt.Sprintf("%s: %s in the last hour", site, people(came))
	letter.Intro = fmt.Sprintf("%s came to %s in the last hour. At this time of day it is usually %d.", people(came), site, usual)
	letter.Link = m.linkTo(site, now.In(m.loc), now.In(m.loc))
	if err := m.send(ctx, letter); err != nil {
		return err
	}
	slog.Info("mailed an alert", "site", site, "visitors", came, "usual", usual)
	return s.SetMeta(key, now.Format(time.RFC3339))
}

// LastHour counts the visitors of the last hour, and how many there usually are:
// the median of the same hour on the 14 days before.
func (s *Store) LastHour(ctx context.Context, site string, now time.Time) (came, usual int, err error) {
	rows, err := s.db.QueryContext(ctx, `
		select (epoch_us(?::timestamp) - epoch_us(ts)) // 86400000000 as day, count(distinct visitor)
		from events where site = ? and ts > ? and ts <= ? and (epoch_us(?::timestamp) - epoch_us(ts)) % 86400000000 < 3600000000
		group by day`, now, site, now.AddDate(0, 0, -14).Add(-time.Hour), now, now)
	if err != nil {
		return 0, 0, err
	}
	defer rows.Close()
	var days [15]int
	for rows.Next() {
		var day, n int
		if err := rows.Scan(&day, &n); err != nil {
			return 0, 0, err
		}
		days[day] = n
	}
	before := slices.Sorted(slices.Values(days[1:]))
	return days[0], before[len(before)/2], rows.Err()
}

func (m *Mailer) linkTo(site string, from, to time.Time) string {
	if m.link == "" {
		return ""
	}
	return m.link + "/?" + url.Values{"site": {site}, "from": {from.Format(time.DateOnly)}, "to": {to.Format(time.DateOnly)}}.Encode()
}

type letter struct {
	Subject, Intro, Link string
	Facts                []letterFact
	Lists                []letterList
}

type letterFact struct{ Name, Value string }

type letterList struct {
	Name string
	Rows []letterRow
}

type letterRow struct {
	Name     string
	Visitors int
}

func letterOf(site string, st *Stats) letter {
	l := letter{Facts: []letterFact{{"Page views", fmt.Sprint(st.Totals.Views)}}}
	if v := st.Totals.Seconds; v != nil {
		l.Facts = append(l.Facts, letterFact{"Reading time", (time.Duration(math.Round(*v)) * time.Second).String()})
	}
	if v := st.Totals.Finished; v != nil {
		l.Facts = append(l.Facts, letterFact{"Finished", fmt.Sprintf("%.0f%%", *v*100)})
	}
	for _, g := range st.Goals {
		share := 0.
		if st.Totals.Visitors > 0 {
			share = float64(g.Visitors) / float64(st.Totals.Visitors) * 100
		}
		l.Facts = append(l.Facts, letterFact{g.Name, fmt.Sprintf("%d (%.1f%%)", g.Visitors, share)})
	}
	for _, b := range []struct{ name, key, empty string }{{"Most visited pages", "page", ""}, {"Where they came from", "source", "Direct or unknown"}} {
		list := letterList{Name: b.name}
		for _, r := range st.Breakdowns[b.key][:min(5, len(st.Breakdowns[b.key]))] {
			name := r.Title
			if name == "" {
				name = r.Value
			}
			if name == "" {
				name = b.empty
			}
			// Both come from strangers: one line each, and not a long one.
			list.Rows = append(list.Rows, letterRow{clip(strings.Join(strings.Fields(name), " "), 120), r.Visitors})
		}
		if len(list.Rows) > 0 {
			l.Lists = append(l.Lists, list)
		}
	}
	return l
}

func people(n int) string {
	if n == 1 {
		return "1 visitor"
	}
	return fmt.Sprintf("%d visitors", n)
}

func compared(now, before int, than string) string {
	if before == 0 {
		return ""
	}
	switch p := int(math.Round(float64(now-before) / float64(before) * 100)); {
	case p > 0:
		return fmt.Sprintf(", %d%% more than %s", p, than)
	case p < 0:
		return fmt.Sprintf(", %d%% fewer than %s", -p, than)
	}
	return ", as many as " + than
}

//go:embed mail.html
var mailHTML string

var (
	htmlLetter = template.Must(template.New("html").Parse(mailHTML))
	textLetter = texttemplate.Must(texttemplate.New("text").Parse(`{{.Intro}}
{{range .Facts}}
{{.Name}}: {{.Value}}{{end}}
{{range .Lists}}
{{.Name}}
{{range .Rows}}{{printf "%6d" .Visitors}}  {{.Name}}
{{end}}{{end}}{{if .Link}}
{{.Link}}
{{end}}`))
)

// message builds the mail, as text and as HTML.
func (m *Mailer) message(l letter) ([]byte, error) {
	var b bytes.Buffer
	parts := multipart.NewWriter(&b)
	var to []string
	for _, a := range m.to {
		to = append(to, a.String())
	}
	_, host, _ := strings.Cut(m.from.Address, "@")
	for _, h := range [][2]string{
		{"From", (&mail.Address{Name: "GoCounter", Address: m.from.Address}).String()}, {"To", strings.Join(to, ", ")},
		{"Subject", mime.QEncoding.Encode("utf-8", l.Subject)}, {"Date", time.Now().Format(time.RFC1123Z)},
		{"Message-ID", "<" + rand.Text() + "@" + host + ">"}, {"Auto-Submitted", "auto-generated"},
		{"MIME-Version", "1.0"}, {"Content-Type", "multipart/alternative; boundary=" + parts.Boundary()},
	} {
		fmt.Fprintf(&b, "%s: %s\r\n", h[0], h[1])
	}
	b.WriteString("\r\n")
	for _, p := range []struct {
		kind string
		fill func(w *quotedprintable.Writer) error
	}{
		{"text/plain", func(w *quotedprintable.Writer) error { return textLetter.Execute(w, l) }},
		{"text/html", func(w *quotedprintable.Writer) error { return htmlLetter.Execute(w, l) }},
	} {
		w, err := parts.CreatePart(textproto.MIMEHeader{"Content-Type": {p.kind + "; charset=utf-8"}, "Content-Transfer-Encoding": {"quoted-printable"}})
		if err != nil {
			return nil, err
		}
		q := quotedprintable.NewWriter(w)
		if err := errors.Join(p.fill(q), q.Close()); err != nil {
			return nil, err
		}
	}
	err := parts.Close() // Writes the end, so before b is read.
	return b.Bytes(), err
}

// isLocal tells whether what goes to a host stays on this machine.
func isLocal(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

var isLocalHost = isLocal // Tests have only servers on this machine.

// Mail servers answer in a few lines. net/smtp would keep an answer without an
// end in memory.
const maxMailAnswer = 1 << 20

// boundedConn reads only so many bytes from a connection.
type boundedConn struct {
	net.Conn
	left int
}

func (c *boundedConn) Read(b []byte) (int, error) {
	if c.left <= 0 {
		return 0, errors.New("the mail server's answers are too long")
	}
	n, err := c.Conn.Read(b[:min(len(b), c.left)])
	c.left -= n
	return n, err
}

func (m *Mailer) send(ctx context.Context, l letter) (err error) {
	msg, err := m.message(l)
	if err != nil {
		return err
	}
	host, port := m.server.Hostname(), m.server.Port()
	secure := &tls.Config{ServerName: host}
	if port == "" {
		port = map[string]string{"smtp": "587", "smtps": "465"}[m.server.Scheme]
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return err
	}
	defer conn.Close()
	conn = &boundedConn{conn, maxMailAnswer}
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	defer context.AfterFunc(ctx, func() { conn.SetDeadline(time.Now()) })() // Stop waiting when the program stops.
	if m.server.Scheme == "smtps" {
		conn = tls.Client(conn, secure)
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer c.Close()
	if m.server.Scheme == "smtp" {
		// Someone between here and the server could hide that it knows STARTTLS.
		if ok, _ := c.Extension("STARTTLS"); ok {
			err = c.StartTLS(secure)
		} else if !isLocalHost(host) {
			err = fmt.Errorf("%s offers no encryption (STARTTLS), so the mail was not sent; use smtps:// or a server on this machine", host)
		}
		if err != nil {
			return err
		}
	}
	if u := m.server.User; u != nil {
		password, _ := u.Password()
		// PlainAuth refuses to send the password over a connection that is not encrypted.
		if err := c.Auth(smtp.PlainAuth("", u.Username(), password, host)); err != nil {
			return err
		}
	}
	if err := c.Mail(m.from.Address); err != nil {
		return err
	}
	for _, a := range m.to {
		if err := c.Rcpt(a.Address); err != nil {
			return err
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	c.Quit() // The mail is accepted; what follows does not matter.
	return nil
}
