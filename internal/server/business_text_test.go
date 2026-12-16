package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalizedManagementMessages(t *testing.T) {
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.DB.Close() })
	home := t.TempDir()
	if err := a.config.Update(func(c *diskConfig) { c.ZeroTier.ZtHome = home }); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "zerotier-one.pid"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	const session = "language-management"
	a.auth.sessions[session] = time.Now().Add(time.Hour)
	handler := a.handler()
	const rules = "/api/networks/" + testNetworkID + "/rules"
	for _, tc := range []struct {
		method, path, body, language, key, want string
		status                                  int
	}{
		{"POST", "/api/networks", "{}", "zh-CN", "error", "请输入网络名称。", 400},
		{"POST", "/api/networks", "{}", "en", "error", "Network name is required", 400},
		{"GET", "/api/settings", "", "zh", "ztError", "zerotier-one.pid 中的进程 ID 无效。", 200},
		{"PUT", rules, `{"source":"accept;\n  invalid;"}`, "zh", "error", "第 2 行，第 3 列：未知的匹配类型“invalid”。", 400},
		{"PUT", rules, `{"source":"accept;\n  invalid;"}`, "en", "error", `Line 2, column 3: Unrecognized match type "invalid".`, 400},
		{"PUT", rules, `{"source":"accept ethertype ipv;"}`, "zh", "error", "第 1 行，第 18 列：数值无效。", 400},
		{"POST", "/api/planet", `{"roots":[]}`, "zh", "error", "Planet 需要 1 至 4 个根节点。", 400},
		{"GET", "/planet", "", "zh", "error", "找不到可下载的 Planet 文件。", 404},
	} {
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		req.Header.Set("Accept-Language", tc.language)
		req.AddCookie(&http.Cookie{Name: sessionName, Value: session})
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		var result map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		message, _ := result[tc.key].(string)
		if w.Code != tc.status || !strings.Contains(message, tc.want) {
			t.Errorf("%s %s (%s): HTTP %d, %s = %q", tc.method, tc.path, tc.language, w.Code, tc.key, message)
		}
		if tc.key == "ztError" && (result["ztState"] != "unknown" || !strings.Contains(message, home)) {
			t.Errorf("missing the machine-readable state or path in the ZeroTier error: %v", result)
		}
	}
}
