package server

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"zerotier-zui/web"

	_ "modernc.org/sqlite"
)

const zuiVersion = "v0.1.0"

type App struct {
	config     *configStore
	DB         *sql.DB
	Dir        string
	ActivePort int
	Shutdown   func(restart bool)
	serviceMu  sync.Mutex
	auth       authentication
}

func openApp(dir string) (*App, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "zui.db")
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE IF NOT EXISTS network_meta (
		id TEXT PRIMARY KEY, description TEXT NOT NULL DEFAULT '', rules_source TEXT)`)
	if err != nil {
		db.Close()
		return nil, err
	}
	cfg, err := openConfig(dir)
	if err != nil {
		db.Close()
		return nil, err
	}
	return &App{DB: db, Dir: dir, config: cfg, auth: newAuthentication()}, nil
}

type httpError struct {
	Status  int
	Message string
}

func (e *httpError) Error() string { return e.Message }
func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(w).Encode(v)
	}
}
func fail(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	var he *httpError
	if errors.As(err, &he) {
		status = he.Status
	}
	send(w, status, map[string]string{"error": localizedText(w, err.Error())})
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		send(w, http.StatusBadRequest, map[string]string{"error": invalidJSONMessage(w, err)})
		return false
	}
	if d.Decode(new(any)) != io.EOF {
		fail(w, &httpError{400, "Expected a single JSON document"})
		return false
	}
	return true
}

// ServeMux supplies the status and Allow header for an unmatched route. Send
// its routing error through the same JSON response path as other API errors.
type routeErrorWriter struct{ http.ResponseWriter }

func (w routeErrorWriter) WriteHeader(status int) {
	fail(w.ResponseWriter, &httpError{status, http.StatusText(status)})
}

func (w routeErrorWriter) Write(p []byte) (int, error) { return len(p), nil }

func adminAPI(m *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h, pattern := m.Handler(r); pattern == "" {
			h.ServeHTTP(routeErrorWriter{w}, r)
			return
		}
		m.ServeHTTP(w, r)
	})
}

// Keep the HTML entry points in sync with web/src/routes.ts.
var pagePath = regexp.MustCompile(`^/(login|network/[0-9A-Fa-f]{16}/(nodes|configuration|rules)/?)$`)

func (a *App) handler() http.Handler {
	admin := http.NewServeMux()
	a.registerNetworks(admin)
	a.registerServices(admin)
	admin.HandleFunc("POST /api/logout", a.logout)
	admin.HandleFunc("POST /api/security/password", a.password)
	admin.HandleFunc("POST /api/security/factor", a.factor)
	assets, err := fs.Sub(web.Assets, "dist")
	if err != nil {
		panic(err)
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /api/session", a.session)
	m.HandleFunc("POST /api/login", a.login)
	m.Handle("/api/", a.authorize(adminAPI(admin)))
	m.HandleFunc("GET /planet", a.downloadPlanet)
	files := http.FileServerFS(assets)
	m.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			setResponseLanguage(w, r)
			http.Error(w, localizedText(w, "Method Not Allowed"), http.StatusMethodNotAllowed)
			return
		}
		if pagePath.MatchString(r.URL.EscapedPath()) {
			http.ServeFileFS(w, r, assets, "index.html")
			return
		}
		files.ServeHTTP(w, r)
	})
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if w.Header().Get("Content-Language") == "" {
			setResponseLanguage(w, r)
		}
		fail(w, &httpError{http.StatusForbidden, "Cross-origin request blocked"})
	}))
	protected := protection.Handler(m)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			setResponseLanguage(w, r)
			w.Header().Set("Cache-Control", "no-store")
		}
		protected.ServeHTTP(w, r)
	})
}
