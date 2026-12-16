package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAdminSessions(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.DB.Close() })
	now := time.Now()
	a.auth.now = func() time.Time { return now }
	handler := a.handler()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.RemoteAddr = "192.0.2.2:12345"
		handler.ServeHTTP(w, r)
	}))
	defer server.Close()
	client := func() *http.Client {
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		return &http.Client{Jar: jar, Transport: server.Client().Transport}
	}
	passwordOnDisk := func() string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, "config.json"))
		if err != nil {
			t.Fatal(err)
		}
		var cfg struct {
			Security struct {
				Password string `json:"password"`
			} `json:"security"`
		}
		if err := json.Unmarshal(b, &cfg); err != nil || cfg.Security.Password == "" {
			t.Fatal("config.json is missing security.password", err)
		}
		return cfg.Security.Password
	}
	initialPassword := passwordOnDisk()
	const nextPassword = "  new private password  "
	alice, bob := client(), client()
	request := func(c *http.Client, method, path string, body any, want int) map[string]any {
		t.Helper()
		var data []byte
		if body != nil {
			var err error
			data, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		req, err := http.NewRequest(method, server.URL+path, bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "zui.example.test"
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Origin", "http://"+req.Host)
		r, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(b, []byte(initialPassword)) || bytes.Contains(b, []byte(nextPassword)) {
			t.Fatalf("%s %s disclosed the management password", method, path)
		}
		if r.StatusCode != want {
			t.Fatalf("%s %s: expected %d, got %d: %s", method, path, want, r.StatusCode, b)
		}
		var out map[string]any
		if len(b) > 0 {
			if err = json.Unmarshal(b, &out); err != nil {
				t.Fatal(err)
			}
		}
		return out
	}
	body := func(p string) map[string]string { return map[string]string{"password": p} }
	request(bob, "GET", "/api/session", nil, 200)
	request(bob, "GET", "/api/settings", nil, 401)
	request(bob, "POST", "/api/login", body("ZUI-demo-2026"), 401)
	request(alice, "POST", "/api/login", body(initialPassword), 200)
	request(bob, "POST", "/api/login", body(initialPassword), 200)
	oldExpiry := request(alice, "GET", "/api/session", nil, 200)["expires"].(float64)
	if err := a.config.Update(func(cfg *diskConfig) { cfg.Server.SessionHours = 1 }); err != nil {
		t.Fatal(err)
	}
	request(alice, "POST", "/api/security/password", map[string]string{"current": "incorrect current password", "next": nextPassword}, 400)
	if passwordOnDisk() != initialPassword {
		t.Fatal("incorrect current password changed the configuration")
	}
	request(alice, "POST", "/api/security/password", map[string]string{"current": initialPassword, "next": nextPassword}, 204)
	if passwordOnDisk() != nextPassword {
		t.Fatal("new password was not saved verbatim in security.password")
	}
	request(bob, "GET", "/api/settings", nil, 401)
	request(bob, "POST", "/api/login", body(initialPassword), 401)
	request(bob, "POST", "/api/login", body(strings.TrimSpace(nextPassword)), 401)
	short := request(bob, "POST", "/api/login", body(nextPassword), 200)["expires"].(float64)
	if oldExpiry-short < 10*3600_000 || request(alice, "GET", "/api/session", nil, 200)["expires"] != oldExpiry {
		t.Fatal("existing session lifetime changed")
	}

	// Choose a code from the previous permitted time step for enrollment so login can use the next one immediately.
	const secret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
	raw, _ := secretEncoding.DecodeString(secret)
	step := now.Unix() / 30
	enroll := totpCode(raw, step-1)
	request(alice, "POST", "/api/security/factor", map[string]string{"current": nextPassword, "secret": secret, "code": enroll}, 204)
	request(bob, "GET", "/api/settings", nil, 401)
	if request(bob, "POST", "/api/login", body(nextPassword), 200)["result"] != "totp" {
		t.Fatal("2FA challenge missing")
	}
	request(bob, "GET", "/api/settings", nil, 401)
	request(bob, "POST", "/api/login", map[string]string{"code": enroll}, 401)
	code := totpCode(raw, step)
	request(bob, "POST", "/api/login", map[string]string{"code": code}, 200)
	request(bob, "GET", "/api/settings", nil, 200)
	// After a restart, retain the edited admin password, the binding, and the consumed code.
	reopened, err := openConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	saved := reopened.Snapshot()
	if saved.Server.SessionHours != 1 || !saved.Security.matches(nextPassword) || saved.Security.Secret != secret || saved.Security.LastStep != step {
		t.Fatal("settings or updated credentials were lost on reopening config.json")
	}
	// Changing the password while the factor is active must preserve the binding and its replay counter.
	request(bob, "POST", "/api/security/password", map[string]string{"current": nextPassword, "next": initialPassword}, 204)
	request(bob, "POST", "/api/security/factor", map[string]string{"current": initialPassword, "code": code}, 400)
	request(bob, "POST", "/api/security/factor", map[string]string{"current": initialPassword, "code": totpCode(raw, step+1)}, 204)
	request(alice, "GET", "/api/settings", nil, 401)
	request(bob, "POST", "/api/logout", nil, 204)
	request(bob, "GET", "/api/settings", nil, 401)
	request(bob, "POST", "/api/login", body(initialPassword), 200)
	a.auth.Lock()
	now = now.Add(time.Hour + time.Second)
	a.auth.Unlock()
	request(bob, "GET", "/api/settings", nil, 401)

	testReq := httptest.NewRequest("POST", "http://zui.example.test/api/logout", nil)
	testReq.Header.Set("Sec-Fetch-Site", "cross-site")
	result := httptest.NewRecorder()
	handler.ServeHTTP(result, testReq)
	if result.Code != 403 {
		t.Fatalf("cross-site logout status %d", result.Code)
	}
}

func TestCookieBehindHTTPSProxy(t *testing.T) {
	for _, proto := range []string{"", "http", "https"} {
		r := httptest.NewRequest("POST", "http://zui.example.test/api/login", nil)
		r.Header.Set("X-Forwarded-Proto", proto)
		w := httptest.NewRecorder()
		putCookie(w, r, sessionName, "session", 60)
		c := w.Result().Cookies()[0]
		if c.Secure != (proto == "https") || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode {
			t.Fatalf("cookie flags for forwarded scheme %q: %+v", proto, c)
		}
	}
}
