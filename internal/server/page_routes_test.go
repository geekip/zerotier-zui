package server

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPageRoutes(t *testing.T) {
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.DB.Close()
	home := t.TempDir()
	if err := a.config.Update(func(c *diskConfig) { c.ZeroTier.ZtHome = home }); err != nil {
		t.Fatal(err)
	}
	h := a.handler()
	request := func(method, path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(method, path, nil))
		return w
	}
	index := request(http.MethodGet, "/")
	if index.Code != http.StatusOK || !strings.HasPrefix(index.Header().Get("Content-Type"), "text/html") {
		t.Fatalf("home: %d %v", index.Code, index.Header())
	}
	for _, path := range []string{
		"/login", "/network/a84ac5c10f001001/nodes", "/network/A84AC5C10F001001/configuration?lang=en",
		"/network/a84ac5c10f001001/rules", "/network/a84ac5c10f001001/rules/",
	} {
		t.Run(path, func(t *testing.T) {
			w := request(http.MethodGet, path)
			if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), index.Body.Bytes()) || w.Header().Get("Content-Type") != index.Header().Get("Content-Type") {
				t.Fatalf("GET: expected the embedded home page, got %d %v", w.Code, w.Header())
			}
			w = request(http.MethodHead, path)
			if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Content-Length") != index.Header().Get("Content-Length") {
				t.Fatalf("HEAD: %d %v, %d body bytes", w.Code, w.Header(), w.Body.Len())
			}
		})
	}
	for _, path := range []string{
		"/login/", "/network/bad/nodes", "/network/a84ac5c10f001001/other", "/network/a84ac5c10f001001/nodes/extra",
		"/network/a84ac5c10f001001/%6eodes", "/missing", "/assets/missing.js", "/planet",
	} {
		if w := request(http.MethodGet, path); w.Code != http.StatusNotFound {
			t.Errorf("GET %s: got %d, want 404", path, w.Code)
		}
	}
	if w := request(http.MethodGet, "/api/settings"); w.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated API: got %d, want 401", w.Code)
	}
	if w := request(http.MethodPost, "/login"); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" {
		t.Errorf("POST /login: %d %v", w.Code, w.Header())
	}
}
