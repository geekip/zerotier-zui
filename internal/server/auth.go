package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type failureWindow struct {
	count int
	until time.Time
}
type authentication struct {
	sync.Mutex
	now        func() time.Time
	sessions   map[string]time.Time
	challenges map[string]time.Time
	failures   map[string]failureWindow
}

func newAuthentication() authentication {
	return authentication{now: time.Now, sessions: make(map[string]time.Time), challenges: make(map[string]time.Time), failures: make(map[string]failureWindow)}
}

func (c credentials) matches(password string) bool {
	stored := sha256.Sum256([]byte(c.Password))
	supplied := sha256.Sum256([]byte(password))
	return subtle.ConstantTimeCompare(stored[:], supplied[:]) == 1
}

const sessionName = "zui_session"
const challengeName = "zui_challenge"

func cookieID(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}
func putCookie(w http.ResponseWriter, r *http.Request, name, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/api/", MaxAge: maxAge, HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"})
}
func authError(w http.ResponseWriter, status int, code, message string) {
	send(w, status, map[string]string{"code": code, "error": localizedText(w, message)})
}
func (a *App) activeSession(r *http.Request) (time.Time, bool) {
	key := cookieID(r, sessionName)
	t := a.auth.sessions[key]
	if !a.auth.now().Before(t) {
		delete(a.auth.sessions, key)
		return time.Time{}, false
	}
	return t, true
}
func (a *App) authorize(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.auth.Lock()
		_, ok := a.activeSession(r)
		a.auth.Unlock()
		if !ok {
			authError(w, 401, "unauthorized", "Sign in to continue")
			return
		}
		next.ServeHTTP(w, r)
	})
}
func (a *App) session(w http.ResponseWriter, r *http.Request) {
	a.auth.Lock()
	defer a.auth.Unlock()
	exp, ok := a.activeSession(r)
	cfg := a.config.Snapshot()
	out := map[string]any{"signedIn": ok, "title": cfg.Server.Title}
	if ok {
		out["expires"] = exp.UnixMilli()
		out["twoFactor"] = cfg.Security.Secret != ""
	}
	send(w, 200, out)
}

// Tokens are in-memory and have absolute deadlines. Discard expired entries when issuing another.
func issue(tokens map[string]time.Time, now, expires time.Time) string {
	for k, t := range tokens {
		if !now.Before(t) {
			delete(tokens, k)
		}
	}
	key := rand.Text()
	tokens[key] = expires
	return key
}
func (a *App) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password *string
		Code     *string
	}
	if !decode(w, r, &in) {
		return
	}
	if (in.Password == nil) == (in.Code == nil) {
		fail(w, &httpError{400, "Provide either password or code"})
		return
	}
	a.auth.Lock()
	defer a.auth.Unlock()
	cfg := a.config.Snapshot()
	c := cfg.Security
	now := a.auth.now()
	peer, _, _ := net.SplitHostPort(r.RemoteAddr)
	key := "password:" + peer
	if in.Code != nil {
		key = "totp"
	}
	if a.limited(w, key, now) {
		return
	}
	if in.Password != nil {
		if !c.matches(*in.Password) {
			a.failed(key, now)
			authError(w, 401, "invalid_password", "Incorrect password")
			return
		}
		delete(a.auth.failures, key)
		if c.Secret != "" {
			delete(a.auth.challenges, cookieID(r, challengeName))
			token := issue(a.auth.challenges, now, now.Add(2*time.Minute))
			putCookie(w, r, challengeName, token, 120)
			send(w, 200, map[string]string{"result": "totp"})
			return
		}
	} else {
		keyID := cookieID(r, challengeName)
		if c.Secret == "" || !now.Before(a.auth.challenges[keyID]) {
			delete(a.auth.challenges, keyID)
			authError(w, 401, "challenge_expired", "Login challenge expired")
			return
		}
		step, ok := verifyCode(c.Secret, *in.Code, c.LastStep, now)
		if !ok {
			a.failed(key, now)
			authError(w, 401, "invalid_code", "Invalid or already used verification code")
			return
		}
		if err := a.config.Update(func(cfg *diskConfig) { cfg.Security.LastStep = step }); err != nil {
			fail(w, err)
			return
		}
		delete(a.auth.failures, key)
		delete(a.auth.challenges, keyID)
		putCookie(w, r, challengeName, "", -1)
	}
	exp := now.Add(time.Duration(cfg.Server.SessionHours) * time.Hour)
	delete(a.auth.sessions, cookieID(r, sessionName))
	token := issue(a.auth.sessions, now, exp)
	putCookie(w, r, sessionName, token, cfg.Server.SessionHours*3600)
	send(w, 200, map[string]any{"result": "ok", "expires": exp.UnixMilli(), "twoFactor": c.Secret != ""})
}
func (a *App) limited(w http.ResponseWriter, key string, now time.Time) bool {
	for k, f := range a.auth.failures {
		if !now.Before(f.until) {
			delete(a.auth.failures, k)
		}
	}
	if a.auth.failures[key].count >= 5 {
		authError(w, 429, "rate_limit", "Too many attempts. Try again in a minute.")
		return true
	}
	return false
}
func (a *App) failed(key string, now time.Time) {
	f := a.auth.failures[key]
	if f.count == 0 {
		f.until = now.Add(time.Minute)
	}
	f.count++
	a.auth.failures[key] = f
}
func (a *App) logout(w http.ResponseWriter, r *http.Request) {
	a.auth.Lock()
	defer a.auth.Unlock()
	delete(a.auth.sessions, cookieID(r, sessionName))
	delete(a.auth.challenges, cookieID(r, challengeName))
	putCookie(w, r, sessionName, "", -1)
	putCookie(w, r, challengeName, "", -1)
	send(w, 204, nil)
}

// Called while holding the credential lock to keep checks and session revocation atomic.
func (a *App) checkChange(w http.ResponseWriter, r *http.Request, current string) (credentials, bool) {
	if _, ok := a.activeSession(r); !ok {
		authError(w, 401, "unauthorized", "Sign in to continue")
		return credentials{}, false
	}
	c := a.config.Snapshot().Security
	if !c.matches(current) {
		authError(w, 400, "invalid_password", "Incorrect current password")
		return c, false
	}
	return c, true
}
func (a *App) revokeOthers(r *http.Request) {
	keep := cookieID(r, sessionName)
	for k := range a.auth.sessions {
		if k != keep {
			delete(a.auth.sessions, k)
		}
	}
	clear(a.auth.challenges)
}
func (a *App) password(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, Next string }
	if !decode(w, r, &in) {
		return
	}
	a.auth.Lock()
	defer a.auth.Unlock()
	if _, ok := a.checkChange(w, r, in.Current); !ok {
		return
	}
	if strings.TrimSpace(in.Next) == "" {
		fail(w, &httpError{400, "New password is required"})
		return
	}
	if err := a.config.Update(func(cfg *diskConfig) { cfg.Security.Password = in.Next }); err != nil {
		fail(w, err)
		return
	}
	a.revokeOthers(r)
	send(w, 204, nil)
}

var secretEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

func totpCode(secret []byte, step int64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], uint64(step))
	h := hmac.New(sha1.New, secret)
	h.Write(buf[:])
	hash := h.Sum(nil)
	offset := hash[len(hash)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(hash[offset:])&0x7fffffff)%1000000)
}
func verifyCode(secret, code string, last int64, now time.Time) (int64, bool) {
	key, err := secretEncoding.DecodeString(secret)
	if err != nil || len(key) != 20 || len(code) != 6 {
		return 0, false
	}
	step := now.Unix() / 30
	for _, s := range []int64{step, step - 1, step + 1} {
		if s > last && subtle.ConstantTimeCompare([]byte(totpCode(key, s)), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}
func (a *App) factor(w http.ResponseWriter, r *http.Request) {
	var in struct{ Current, Code, Secret string }
	if !decode(w, r, &in) {
		return
	}
	a.auth.Lock()
	defer a.auth.Unlock()
	c, ok := a.checkChange(w, r, in.Current)
	if !ok {
		return
	}
	if (in.Secret == "") == (c.Secret == "") {
		fail(w, &httpError{409, "Two-step verification state changed"})
		return
	}
	secret, last := c.Secret, c.LastStep
	if in.Secret != "" {
		secret, last = in.Secret, -1
	}
	now := a.auth.now()
	if a.limited(w, "totp", now) {
		return
	}
	step, ok := verifyCode(secret, in.Code, last, now)
	if !ok {
		a.failed("totp", now)
		authError(w, 400, "invalid_code", "Invalid or already used verification code")
		return
	}
	if in.Secret == "" {
		step = -1
	}
	if err := a.config.Update(func(cfg *diskConfig) {
		cfg.Security.Secret, cfg.Security.LastStep = in.Secret, step
	}); err != nil {
		fail(w, err)
		return
	}
	delete(a.auth.failures, "totp")
	a.revokeOthers(r)
	send(w, 204, nil)
}
