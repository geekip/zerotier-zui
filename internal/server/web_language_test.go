package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAPILanguageFollowsEachRequest(t *testing.T) {
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.DB.Close() })
	const session = "test-language-session"
	a.auth.sessions[session] = time.Now().Add(time.Hour)
	h := a.handler()

	// Reuse one session across simultaneous English and Chinese requests.
	for _, tc := range []struct {
		name, path, accept, lang, want string
		status                         int
	}{
		{"weighted Chinese", "/api/unknown", "fr, en;q=0.1, zh-CN;q=0.8", "zh", "找不到请求的资源。", 404},
		{"English", "/api/unknown", "en-US, zh;q=0.5", "en", "Not Found", 404},
		{"explicit link", "/api/unknown?lang=zh", "en", "zh", "找不到请求的资源。", 404},
		{"Chinese excluded", "/api/unknown", "ja, zh;q=0", "en", "Not Found", 404},
		{"no preference", "/api/unknown", "", "en", "Not Found", 404},
		{"wrong method", "/api/security/password", "zh-TW", "zh", "该资源不支持此请求方法。", 405},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodGet, tc.path, nil)
			r.Header.Set("Accept-Language", tc.accept)
			r.AddCookie(&http.Cookie{Name: sessionName, Value: session})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var b struct{ Error string }
			if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || w.Header().Get("Content-Language") != tc.lang ||
				w.Header().Get("Vary") != "Accept-Language" || b.Error != tc.want {
				t.Fatalf("HTTP %d, headers %v, message %q", w.Code, w.Header(), b.Error)
			}
			if tc.status == 405 && w.Header().Get("Allow") != "POST" {
				t.Fatal("lost allowed method on localized error", w.Header())
			}
		})
	}
}

func TestLocalizedAPIProblems(t *testing.T) {
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.DB.Close() })
	h := a.handler()
	for _, tc := range []struct {
		name, path, language, body string
		status                     int
		code, want                 string
	}{
		{"login", "/api/login", "zh", `{"password":"incorrect"}`, 401, "invalid_password", "管理密码不正确。"},
		{"English login", "/api/login", "en", `{"password":"incorrect"}`, 401, "invalid_password", "Incorrect password"},
		{"incomplete JSON", "/api/login", "zh", `{`, 400, "", "JSON 请求体不完整。"},
		{"unknown field", "/api/login", "zh", `{"test":1}`, 400, "", "JSON 含有未知字段 \"test\"。"},
		{"trailing JSON", "/api/login", "zh", `{} {}`, 400, "", "请求体只能包含一份 JSON 文档。"},
		{"session required", "/api/logout", "zh", `{}`, 401, "unauthorized", "请先登录。"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(tc.body))
			r.Header.Set("Accept-Language", tc.language)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			var msg struct{ Error, Code string }
			if err := json.Unmarshal(w.Body.Bytes(), &msg); err != nil {
				t.Fatal(err)
			}
			if w.Code != tc.status || msg.Code != tc.code || msg.Error != tc.want || w.Header().Get("Content-Language") != tc.language {
				t.Fatalf("HTTP %d, language %q, problem %+v", w.Code, w.Header().Get("Content-Language"), msg)
			}
		})
	}
	r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	r.Header.Set("Accept-Language", "zh")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "跨来源请求已被阻止。") {
		t.Fatalf("cross-origin error: %d %s", w.Code, w.Body)
	}
}
