package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

// Codes of an authenticator app (RFC 6238, with the only settings that all apps
// know: SHA-1, six digits, 30 seconds), and recovery codes for a lost phone.

const (
	codeSeconds   = 30
	recoveryCodes = 8
)

var base32Text = base32.StdEncoding.WithPadding(base32.NoPadding)

func appCode(secret []byte, step int64) string {
	m := hmac.New(sha1.New, secret)
	m.Write(binary.BigEndian.AppendUint64(nil, uint64(step)))
	sum := m.Sum(nil)
	n := binary.BigEndian.Uint32(sum[sum[len(sum)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// matchCode finds the step a code belongs to. Clocks may differ by one step.
func matchCode(secret []byte, code string, now time.Time, after int64) (int64, bool) {
	step := now.Unix() / codeSeconds
	for s := step - 1; s <= step+1; s++ {
		if s > after && subtle.ConstantTimeCompare([]byte(appCode(secret, s)), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}

var wrongCode = refusal{http.StatusForbidden, "That code is not right, or was used before. Wait for the next one."}

// plainCode drops the spaces and dashes that make codes easier to read.
func plainCode(code string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(strings.TrimSpace(code)))
}

// checkCode looks at a code of the app. Six digits can be guessed, so there are
// few tries for all addresses together. Only someone with the password gets here,
// and recovery codes and passkeys work meanwhile.
func (a *Auth) checkCode(secret []byte, code string, after int64) (int64, error) {
	if !a.codes.Allow("") {
		return 0, refusal{http.StatusTooManyRequests, "Too many codes were tried. Use a recovery code or a passkey, or wait an hour."}
	}
	step, ok := matchCode(secret, code, time.Now(), after)
	if !ok {
		return 0, wrongCode
	}
	return step, nil
}

// useCode takes a code of the app or a recovery code. Each works once.
func (a *Auth) useCode(code string) error {
	code = plainCode(code)
	return a.change(false, func(f *factors) error {
		if len(code) == 6 {
			step, err := a.checkCode(f.Secret, code, f.LastStep)
			f.LastStep = step
			return err
		}
		hash := sha256.Sum256([]byte(code))
		i := slices.IndexFunc(f.Recovery, func(h []byte) bool { return subtle.ConstantTimeCompare(h, hash[:]) == 1 })
		if i < 0 {
			return wrongCode
		}
		f.Recovery = slices.Delete(slices.Clone(f.Recovery), i, i+1)
		return nil
	})
}

// newRecovery makes codes of 80 random bits, too many to guess, so a plain hash
// is enough to store.
func newRecovery() (codes []string, hashes [][]byte) {
	for range recoveryCodes {
		c := rand.Text()[:16]
		hash := sha256.Sum256([]byte(c))
		codes = append(codes, c[:4]+"-"+c[4:8]+"-"+c[8:12]+"-"+c[12:])
		hashes = append(hashes, hash[:])
	}
	return codes, hashes
}

// NewSecret suggests a secret for the app. Nothing is kept until CodesOn.
func (a *Auth) NewSecret(w http.ResponseWriter, r *http.Request) {
	secret := make([]byte, 20)
	rand.Read(secret)
	writeJSON(w, map[string]string{"secret": base32Text.EncodeToString(secret)})
}

// CodesOn asks for a code before it turns codes on: the proof that the app has
// the secret. Sessions from before end, because they needed no code.
func (a *Auth) CodesOn(w http.ResponseWriter, r *http.Request) {
	var req struct{ Password, Secret, Code string }
	err := a.readSmall(w, r, &req)
	if err == nil {
		err = a.checkPassword(req.Password)
	}
	secret, bad := base32Text.DecodeString(req.Secret)
	if err == nil && (bad != nil || len(secret) != 20) {
		err = refusal{http.StatusBadRequest, "invalid secret"}
	}
	codes, hashes := newRecovery()
	if err == nil {
		err = a.change(true, func(f *factors) error {
			if f.Secret != nil {
				return refusal{http.StatusConflict, "Codes are on already. Turn them off first to use another app."}
			}
			step, err := a.checkCode(secret, plainCode(req.Code), 0)
			f.Secret, f.LastStep, f.Recovery = secret, step, hashes
			return err
		})
	}
	a.giveRecovery(w, r, codes, err)
}

// NewRecovery replaces the recovery codes.
func (a *Auth) NewRecovery(w http.ResponseWriter, r *http.Request) {
	codes, hashes := newRecovery()
	err := a.confirmed(w, r, false, func(f *factors) error {
		if f.Secret == nil {
			return refusal{http.StatusConflict, "Codes are off, so there is nothing to recover."}
		}
		f.Recovery = hashes
		return nil
	})
	a.giveRecovery(w, r, codes, err)
}

// giveRecovery shows recovery codes, the only time they can be read.
func (a *Auth) giveRecovery(w http.ResponseWriter, r *http.Request, codes []string, err error) {
	if err != nil {
		refuse(w, err)
		return
	}
	a.start(w, r) // Turning codes on ended this session too.
	writeJSON(w, map[string][]string{"recovery": codes})
}

func (a *Auth) CodesOff(w http.ResponseWriter, r *http.Request) {
	err := a.confirmed(w, r, false, func(f *factors) error {
		f.Secret, f.LastStep, f.Recovery = nil, 0, nil
		return nil
	})
	if err != nil {
		refuse(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// confirmed makes a change if the request has the password, so that an open
// dashboard is not enough to change how to sign in.
func (a *Auth) confirmed(w http.ResponseWriter, r *http.Request, endSessions bool, edit func(*factors) error) error {
	var req struct{ Password string }
	if err := a.readSmall(w, r, &req); err != nil {
		return err
	}
	if err := a.checkPassword(req.Password); err != nil {
		return err
	}
	return a.change(endSessions, edit)
}
