package app

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"github.com/mileusna/useragent"
)

// A passkey signs in alone, without password or code: the device checks who holds
// it. It works only at the address where it was made. That address comes from the
// browser when the owner adds it, so nothing about it has to be set up.

type passkey struct {
	Key    webauthn.Credential `json:"key"`
	Origin string              `json:"origin"`
	Name   string              `json:"name"`
	Added  time.Time           `json:"added"`
	Used   *time.Time          `json:"used,omitempty"`
}

func (p passkey) id() string { return base64.RawURLEncoding.EncodeToString(p.Key.ID) }

const maxPasskeys = 20

// owner is the only user there is, with the passkeys of one address.
type owner struct {
	id   []byte
	keys []webauthn.Credential
}

func (o owner) WebAuthnID() []byte                         { return o.id }
func (o owner) WebAuthnName() string                       { return "GoCounter" }
func (o owner) WebAuthnDisplayName() string                { return "GoCounter" }
func (o owner) WebAuthnCredentials() []webauthn.Credential { return o.keys }

func (f factors) owner(origin string) owner {
	o := owner{id: f.User}
	for _, p := range f.Passkeys {
		if p.Origin == origin {
			o.keys = append(o.keys, p.Key)
		}
	}
	return o
}

// A ceremony is the time between a question to a passkey and its answer. Each
// question is answered at most once, and forgotten after a few minutes:
//
//	open ──answered in time, by the same kind──▶ gone, and the answer is checked
//	open ──too late, or another kind──────────▶ gone, and the answer is refused
//	open ──ceremonyTime passed────────────────▶ gone with the next begin
type ceremony struct {
	session webauthn.SessionData
	origin  string
	kind    ceremonyKind
	ends    time.Time
}

// ceremonyKind keeps a question to sign in from being answered as one to add a
// passkey, and the other way round.
type ceremonyKind int

const (
	signingIn ceremonyKind = iota
	addingKey
)

type ceremonies struct {
	mu   sync.Mutex
	open map[string]ceremony // By challenge.
}

const (
	ceremonyTime  = 5 * time.Minute
	maxCeremonies = 1000 // Strangers can start them too.
)

func (c *ceremonies) begin(s *webauthn.SessionData, origin string, kind ceremonyKind) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := time.Now()
	if c.open == nil {
		c.open = map[string]ceremony{}
	}
	for k, v := range c.open {
		if now.After(v.ends) {
			delete(c.open, k)
		}
	}
	if len(c.open) >= maxCeremonies {
		var oldestKey string
		var oldest time.Time
		for k, v := range c.open {
			if oldestKey == "" || v.ends.Before(oldest) {
				oldestKey, oldest = k, v.ends
			}
		}
		delete(c.open, oldestKey)
	}
	c.open[s.Challenge] = ceremony{*s, origin, kind, now.Add(ceremonyTime)}
	return nil
}

func (c *ceremonies) end(challenge string, kind ceremonyKind) (ceremony, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.open[challenge]
	delete(c.open, challenge)
	if !ok || v.kind != kind || time.Now().After(v.ends) {
		return v, refusal{http.StatusForbidden, "That took too long. Try again."}
	}
	return v, nil
}

// relyingParty checks passkeys for one address, such as https://stats.example.com.
func relyingParty(origin string) (*webauthn.WebAuthn, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || origin != u.Scheme+"://"+u.Host {
		return nil, refusal{http.StatusBadRequest, "The browser did not say which address this is."}
	}
	host := u.Hostname()
	if net.ParseIP(host) != nil {
		return nil, refusal{http.StatusBadRequest, "Passkeys need a domain name, not an IP address such as " + host + ". On your own computer, open localhost instead."}
	}
	if local := host == "localhost" || strings.HasSuffix(host, ".localhost"); u.Scheme != "https" && !local {
		return nil, refusal{http.StatusBadRequest, "Passkeys need HTTPS."}
	}
	required := true
	party, err := webauthn.New(&webauthn.Config{RPID: host, RPDisplayName: "GoCounter", RPOrigins: []string{origin},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{RequireResidentKey: &required,
			ResidentKey: protocol.ResidentKeyRequirementRequired, UserVerification: protocol.VerificationRequired}})
	if err != nil {
		return nil, why("passkey", err, refusal{http.StatusBadRequest, "Passkeys do not work at this address."})
	}
	return party, nil
}

// requestOrigin is the address the browser used to reach this server, never one
// named in the query. Browsers send it as Origin with every POST, and it is what
// they sign, so it stays right behind a proxy that does not say it speaks HTTPS.
// A GET such as SignInWays has only the host, and the scheme of the connection.
func requestOrigin(r *http.Request) string {
	if origin := r.Header.Get("Origin"); origin != "" {
		return origin
	}
	scheme := "http"
	if overHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

// SignInWays tells the sign-in form whether to offer passkeys.
func (a *Auth) SignInWays(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.ways.Allow(limitKey(clientIP(r, a.ipHeader))) {
		http.Error(w, "Too many requests. Wait a minute and try again.", http.StatusTooManyRequests)
		return
	}
	has := len(a.current().owner(requestOrigin(r)).keys) > 0
	writeJSON(w, map[string]bool{"passkey": has})
}

var tooManyPasskeys = refusal{http.StatusConflict, "There are too many passkeys. Remove one first."}

// PasskeyAdd checks the password and asks the browser for a new passkey.
func (a *Auth) PasskeyAdd(w http.ResponseWriter, r *http.Request) {
	origin := requestOrigin(r)
	party, err := relyingParty(origin)
	if err != nil {
		refuse(w, err)
		return
	}
	var f factors
	_, err = a.confirmed(w, r, false, func(now *factors) error {
		if len(now.Passkeys) >= maxPasskeys {
			return tooManyPasskeys
		}
		if now.User == nil {
			now.User = make([]byte, 32)
			rand.Read(now.User)
		}
		f = *now
		return nil
	})
	if err != nil {
		refuse(w, err)
		return
	}
	o := f.owner(origin)
	options, session, err := party.BeginRegistration(o, webauthn.WithExclusions(webauthn.Credentials(o.keys).CredentialDescriptors()))
	if err == nil {
		err = a.waiting.begin(session, origin, addingKey)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, options)
}

const maxPasskeyAnswer = 64 << 10

// PasskeyAdded keeps the passkey that the browser made.
func (a *Auth) PasskeyAdded(w http.ResponseWriter, r *http.Request) {
	failed := refusal{http.StatusBadRequest, "The passkey could not be added. Try again."}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPasskeyAnswer))
	if err != nil {
		refuse(w, failed)
		return
	}
	answer, err := protocol.ParseCredentialCreationResponseBytes(body)
	if err != nil {
		refuse(w, why("adding a passkey", err, failed))
		return
	}
	c, err := a.waiting.end(answer.Response.CollectedClientData.Challenge, addingKey)
	if err != nil {
		refuse(w, err)
		return
	}
	party, err := relyingParty(c.origin)
	if err != nil {
		refuse(w, err)
		return
	}
	made, err := party.CreateCredential(a.current().owner(c.origin), c.session, answer)
	if err != nil {
		refuse(w, why("adding a passkey", err, failed))
		return
	}
	made.Attestation = webauthn.CredentialAttestation{} // Not needed again, and it can be large.
	_, _, err = a.changeReq(r, false, func(f *factors) error {
		if len(f.Passkeys) >= maxPasskeys {
			return tooManyPasskeys
		}
		if slices.ContainsFunc(f.Passkeys, func(p passkey) bool { return bytes.Equal(p.Key.ID, made.ID) }) {
			return refusal{http.StatusConflict, "That passkey was added already."}
		}
		f.Passkeys = append(slices.Clone(f.Passkeys), passkey{Key: *made, Origin: c.origin,
			Name: deviceName(r.UserAgent()), Added: time.Now().UTC().Truncate(time.Second)})
		return nil
	})
	if err != nil {
		refuse(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// PasskeyDelete also ends all other sessions: the passkey may have been on a
// device that was lost while signed in.
func (a *Auth) PasskeyDelete(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	key, err := a.confirmed(w, r, true, func(f *factors) error {
		left := slices.DeleteFunc(slices.Clone(f.Passkeys), func(p passkey) bool { return p.id() == id })
		if len(left) == len(f.Passkeys) {
			return refusal{http.StatusNotFound, "That passkey is gone already."}
		}
		f.Passkeys = left
		return nil
	})
	if err != nil {
		refuse(w, err)
		return
	}
	a.startWith(w, r, key)
	w.WriteHeader(http.StatusNoContent)
}

// PasskeyAsk begins a sign-in with a passkey. The answer does not list the
// passkeys, because anyone can ask.
func (a *Auth) PasskeyAsk(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.limit.Allow(limitKey(clientIP(r, a.ipHeader))) {
		refuse(w, refusal{http.StatusTooManyRequests, "Too many attempts. Wait a minute and try again."})
		return
	}
	origin := requestOrigin(r)
	party, err := relyingParty(origin)
	if err == nil && len(a.current().owner(origin).keys) == 0 {
		err = refusal{http.StatusNotFound, "No passkey was added at this address yet. Use the password."}
	}
	if err != nil {
		refuse(w, err)
		return
	}
	options, session, err := party.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err == nil {
		err = a.waiting.begin(session, origin, signingIn)
	}
	if err != nil {
		refuse(w, err)
		return
	}
	writeJSON(w, options)
}

// PasskeyLogin signs in with a passkey's answer.
func (a *Auth) PasskeyLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if !a.answers.Allow(limitKey(clientIP(r, a.ipHeader))) {
		refuse(w, refusal{http.StatusTooManyRequests, "Too many attempts. Wait a minute and try again."})
		return
	}
	failed := refusal{http.StatusUnauthorized, "That passkey does not work here. It may have been removed."}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPasskeyAnswer))
	if err != nil {
		refuse(w, failed)
		return
	}
	answer, err := protocol.ParseCredentialRequestResponseBytes(body)
	if err != nil {
		refuse(w, why("passkey", err, failed))
		return
	}
	c, err := a.waiting.end(answer.Response.CollectedClientData.Challenge, signingIn)
	if err != nil {
		refuse(w, err)
		return
	}
	party, err := relyingParty(c.origin)
	if err != nil {
		refuse(w, err)
		return
	}
	// Checked while nothing else changes, so a passkey removed meanwhile fails.
	key, _, err := a.change(false, func(f *factors) error {
		_, used, err := party.ValidatePasskeyLogin(func(_, _ []byte) (webauthn.User, error) {
			return f.owner(c.origin), nil
		}, c.session, answer)
		if err != nil {
			return why("passkey", err, failed)
		}
		if used.Authenticator.CloneWarning {
			return why("passkey", errors.New("its counter went back, so there may be a copy"), failed)
		}
		f.Passkeys = slices.Clone(f.Passkeys)
		now := time.Now().UTC().Truncate(time.Second)
		for i := range f.Passkeys {
			if p := &f.Passkeys[i]; bytes.Equal(p.Key.ID, used.ID) {
				p.Key, p.Used = *used, &now
			}
		}
		return nil
	})
	if err != nil {
		refuse(w, err)
		return
	}
	a.startWith(w, r, key)
	w.WriteHeader(http.StatusNoContent)
}

// why logs what the library found, and gives the person a sentence.
func why(what string, err error, told refusal) refusal {
	detail := err.Error()
	var p *protocol.Error
	if errors.As(err, &p) {
		detail += ": " + p.DevInfo
	}
	slog.Warn(what, "err", detail)
	return told
}

// deviceName tells passkeys apart, such as "Safari on iOS".
func deviceName(agent string) string {
	ua := useragent.Parse(clip(agent, maxHeaderText))
	name, _ := browserName(ua)
	if name == "" || ua.OS == "" {
		return ""
	}
	return clip(name+" on "+ua.OS, 60)
}
