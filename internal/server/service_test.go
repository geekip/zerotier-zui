package server

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// ZeroTier One 1.16.2 idtool genmoon reference, distributed by ztnet-go in
// internal/compat/testdata/zerotier-world-1.16.2.json. These are fixture keys.
func TestOfficialPlanetWireFormat(t *testing.T) {
	expected, _ := hex.DecodeString("010000000011223344000001a25e82327f00d08024420e20abd1a05eb1a1dc697726d72e910f9f90697533c3928f521d5a6d4544b624e9f8dc59600176f7045c4266aaf684d3b2515ae27d4901c70c21d8caa01bcfe3ac3267d217ef18ca947dd19f4411a7cf6e16c57a0fe1f0095a33c0523f839b473362ab3b4e587e57a3b6192c4449600f5c055a338927c4e989950f6977b6cad3319f3a637af882d30623a4e7e728e7d786408b862d49491115d95201b0af9937170089d7987acc547d49a7430d0e143ff653da9ad85e5e8953bba0c5d13c806fce58a8b82b2fe61d614141a48878785dbf2db8548cf98cc658e34ad367cafd07c236000204cb00710b27090620010db80000000000000000000000112709")
	seed, _ := hex.DecodeString("e0ce568d9be01c24333568c223555954b2b3cc8fd75861779bc6f6042bd42b8c8ff0d04a8b0acdfe60c86c5c6bf1f4b23b9aa14d39f281955b9b175632cbe3bc")
	w, err := parsePlanet(expected)
	if err != nil {
		t.Fatal(err)
	}
	if w.ID != "11223344" || w.Timestamp != 1796881920639 || len(w.Roots) != 1 || w.Roots[0].Endpoints[1] != "2001:db8::11/9993" {
		t.Fatalf("incorrect official world: %+v", w)
	}
	tail, err := worldRoots(w.Roots)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := signPlanet(0x11223344, w.Timestamp, seed, tail)
	if err != nil || !bytes.Equal(actual, expected) {
		t.Fatalf("official ZeroTier signature or serialization mismatch: %v", err)
	}
}

func TestPlanetFileReplacement(t *testing.T) {
	a := &App{Dir: t.TempDir()}
	c := daemonConfig{ZtHome: t.TempDir()}
	roots := []planetRoot{{"b0af993717:0:89d7987acc547d49a7430d0e143ff653da9ad85e5e8953bba0c5d13c806fce58a8b82b2fe61d614141a48878785dbf2db8548cf98cc658e34ad367cafd07c236", []string{"127.0.0.1/9993"}}}
	first, err := a.installPlanet(c, roots)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := readPlanet(c.ZtHome)
	if err != nil {
		t.Fatal(err)
	}
	old := roots[0]
	bad := []planetRoot{{old.Identity, []string{"not-an-address"}}}
	if _, err = a.installPlanet(c, bad); err == nil {
		t.Fatal("invalid address accepted")
	}
	unchanged, _, _ := readPlanet(c.ZtHome)
	if !bytes.Equal(b, unchanged) {
		t.Fatal("invalid edit changed running file")
	}
	second, err := a.installPlanet(c, roots)
	if err != nil || second.ID != first.ID || second.Timestamp <= first.Timestamp {
		t.Fatalf("update continuity: %+v %v", second, err)
	}
	if err := os.Remove(filepath.Join(a.Dir, "planet-signing.key")); err != nil {
		t.Fatal(err)
	}
	if _, err = a.installPlanet(c, roots); err == nil {
		t.Fatal("updated a custom world without its key")
	}
}

func TestLocalConfPreservesUnownedSettings(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "local.conf")
	if err := os.WriteFile(path, []byte(`{"other":9223372036854775807,"settings":{"primaryPort":9993,"enableWebServer":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := readLocalConf(home)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.withPort(9012)
	if err != nil {
		t.Fatal(err)
	}
	if err = replaceFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
	restored, err := readLocalConf(home)
	if err != nil || restored.port != 9012 || string(restored.root["other"]) != "9223372036854775807" || string(restored.settings["enableWebServer"]) != "false" {
		t.Fatalf("local.conf: %s, %v", b, err)
	}
	st, err := os.Stat(path)
	if err != nil || st.Mode().Perm() != 0600 {
		t.Fatalf("permissions: %v %v", st, err)
	}
}

func freeZtPort(t *testing.T) int {
	t.Helper()
	c, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := c.Addr().(*net.TCPAddr).Port
	c.Close()
	return p
}

func TestRealZeroTierServiceAndPlanet(t *testing.T) {
	bin := os.Getenv("ZUI_TEST_ZEROTIER")
	if bin == "" {
		t.Skip("set ZUI_TEST_ZEROTIER to an official zerotier-one executable")
	}
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.DB.Close()
	c := daemonConfig{ZtHome: t.TempDir(), ZtPath: bin}
	if b, err := exec.Command(filepath.Join(filepath.Dir(bin), "zerotier-idtool"), "generate", filepath.Join(c.ZtHome, "identity.secret"), filepath.Join(c.ZtHome, "identity.public")).CombinedOutput(); err != nil {
		t.Fatalf("idtool: %v %s", err, b)
	}
	info, err := localPlanetInfo(c)
	if err != nil {
		t.Fatal(err)
	}
	p := freeZtPort(t)
	s := settingsInput{Title: "ZUI", WebPort: 8080, SessionHours: 12, ZtPath: relativeToZUI(t, bin), ZtHome: relativeToZUI(t, c.ZtHome), ZtPort: p}
	// Prepare an isolated custom world before starting the daemon; only this
	// instance is its root and all of its stable endpoints are loopback.
	if _, err = a.installPlanet(c, []planetRoot{{info.LocalIdentity, []string{"127.0.0.1/" + strconv.Itoa(p)}}}); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(c.ZtHome, "local.conf"), []byte(`{"settings":{"portMappingEnabled":false,"allowTcpFallbackRelay":false,"allowSecondaryPort":false}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err = a.putSettings(s); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := controlDaemon(c, "stop"); err != nil {
			t.Errorf("stop: %v", err)
		}
	}()
	m := http.NewServeMux()
	a.registerServices(m)
	start := httptest.NewRecorder()
	m.ServeHTTP(start, httptest.NewRequest("POST", "/api/services/zerotier/start", nil))
	if start.Code != 200 {
		t.Fatalf("start using configured paths: %d %s", start.Code, start.Body)
	}
	origPID, err := daemonPID(c)
	if err != nil || origPID == 0 {
		t.Fatalf("could not verify real PID: %d %v", origPID, err)
	}
	actual, err := a.currentSettings()
	if err != nil || actual.ZtState != "running" || actual.ActiveZtPort != p || actual.ZtVersion == "" {
		t.Fatalf("running status: %+v %v", actual, err)
	}
	var runtime map[string]json.RawMessage
	if err = a.zt("GET", "/status", nil, &runtime); err != nil {
		t.Fatal(err)
	}
	var planetID uint64
	if err = json.Unmarshal(runtime["planetWorldId"], &planetID); err != nil {
		t.Fatal(err)
	}
	_, installed, err := readPlanet(c.ZtHome)
	if err != nil || strconv.FormatUint(planetID, 16) != installed.ID {
		t.Fatalf("daemon did not load custom Planet: runtime %x, file %+v, %v", planetID, installed, err)
	}
	s.ZtPort = freeZtPort(t)
	if err = a.putSettings(s); err != nil {
		t.Fatal(err)
	}
	before, err := a.currentSettings()
	if err != nil || before.ZtPort != s.ZtPort || before.ActiveZtPort != p {
		t.Fatalf("before restart: %+v %v", before, err)
	}
	payload, _ := json.Marshal(map[string]any{"roots": []planetRoot{{info.LocalIdentity, []string{"127.0.0.1/" + strconv.Itoa(s.ZtPort)}}}})
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("POST", "/api/planet", bytes.NewReader(payload)))
	if w.Code != 200 {
		t.Fatalf("install: %d %s", w.Code, w.Body.String())
	}
	var updated planetInfo
	if err = json.Unmarshal(w.Body.Bytes(), &updated); err != nil || updated.RestartError != "" || updated.World.ID != installed.ID || updated.World.Timestamp <= installed.Timestamp {
		t.Fatalf("update: %s %v", w.Body, err)
	}
	next, err := a.currentSettings()
	if err != nil || next.ActiveZtPort != s.ZtPort || !next.ZtRunning {
		t.Fatalf("after restart: %+v %v", next, err)
	}
	newPID, err := daemonPID(c)
	if err != nil || newPID == origPID {
		t.Fatalf("PID did not change: %d %d %v", origPID, newPID, err)
	}
	response := httptest.NewRecorder()
	a.handler().ServeHTTP(response, httptest.NewRequest("GET", "/planet", nil))
	b, _, err := readPlanet(c.ZtHome)
	if err != nil || response.Code != 200 || !bytes.Equal(response.Body.Bytes(), b) {
		t.Fatal("public download differs from active file")
	}
	t.Logf("ZeroTier %s, native port %d -> %d, loaded custom Planet and downloaded %d bytes", next.ZtVersion, p, s.ZtPort, len(b))
}

func TestStoppedSettingsAndUnknownDaemon(t *testing.T) {
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Service settings must remain usable while the network metadata store is closed.
	if err := a.DB.Close(); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(t.TempDir(), "not-installed")
	s := settingsInput{Title: "Local manager", WebPort: 8111, SessionHours: 480, ZtPath: "/missing/zerotier-one", ZtHome: home, ZtPort: 9993}
	if err = a.putSettings(s); err != nil {
		t.Fatal(err)
	}
	settings, err := a.currentSettings()
	if err != nil || settings.ZuiVersion != zuiVersion || settings.ZtState != "stopped" || settings.Title != s.Title || settings.WebPort != s.WebPort {
		t.Fatalf("settings with no daemon: %+v %v", settings, err)
	}
	s.ZtPort = 9995
	if err = a.putSettings(s); err != nil {
		t.Fatal(err)
	}
	portConfig, err := readLocalConf(home)
	if err != nil || portConfig.port != s.ZtPort {
		t.Fatalf("new daemon directory: %+v %v", portConfig, err)
	}
	if err = os.WriteFile(filepath.Join(home, "zerotier-one.pid"), []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	settings, err = a.currentSettings()
	if err != nil || settings.ZtState != "unknown" || settings.ZtError == "" {
		t.Fatalf("unverifiable PID: %+v %v", settings, err)
	}
	if err = controlDaemon(daemonConfig{ZtHome: home, ZtPath: s.ZtPath}, "stop"); err == nil {
		t.Fatal("accepted stop with unverifiable PID")
	}
}

func TestSettingsFileRollback(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.DB.Close()
	home := t.TempDir()
	path := filepath.Join(home, "local.conf")
	original := []byte(`{"settings":{"primaryPort":9101,"portMappingEnabled":false}}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	before := a.config.Snapshot()
	configPath := filepath.Join(dir, "config.json")
	// A directory at the file path makes rename fail even when tests run as root.
	if err := os.Rename(configPath, configPath+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(configPath, 0700); err != nil {
		t.Fatal(err)
	}
	next := settingsInput{Title: "New manager", WebPort: 8888, SessionHours: 3, ZtPath: "/usr/sbin/zerotier-one", ZtHome: home, ZtPort: 9102}
	if err := a.putSettings(next); err == nil {
		t.Fatal("settings succeeded despite unwritable config.json")
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, original) || !reflect.DeepEqual(a.config.Snapshot(), before) {
		t.Fatalf("failed save changed settings or ZeroTier local.conf: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := a.putSettings(next); err == nil {
		t.Fatal("settings unexpectedly succeeded without a writable config.json")
	}
	if _, err = os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("failed save created local.conf: %v", err)
	}
}

func TestPlanetReplacedBeforeServiceError(t *testing.T) {
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer a.DB.Close()
	home := t.TempDir()
	s := settingsInput{Title: "Local manager", WebPort: 8080, SessionHours: 12, ZtPath: filepath.Join(home, "missing-daemon"), ZtHome: home, ZtPort: 9993}
	if err = a.putSettings(s); err != nil {
		t.Fatal(err)
	}
	pub := "1122334455:0:" + strings.Repeat("12", 64)
	payload, _ := json.Marshal(map[string]any{"roots": []planetRoot{{pub, []string{"127.0.0.1/9993"}}}})
	m := http.NewServeMux()
	a.registerServices(m)
	w := httptest.NewRecorder()
	m.ServeHTTP(w, httptest.NewRequest("POST", "/api/planet", bytes.NewReader(payload)))
	var out planetInfo
	if err = json.Unmarshal(w.Body.Bytes(), &out); err != nil || w.Code != 200 || out.World == nil || out.RestartError == "" {
		t.Fatalf("partial result: %s %v", w.Body, err)
	}
	rc := httptest.NewRecorder()
	a.downloadPlanet(rc, httptest.NewRequest("GET", "/planet", nil))
	file, err := os.ReadFile(filepath.Join(home, "planet"))
	if err != nil || !bytes.Equal(file, rc.Body.Bytes()) {
		t.Fatalf("download after failed restart: %s %v", rc.Body, err)
	}
	if err = os.Remove(filepath.Join(home, "planet")); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(filepath.Join(a.Dir, "planet-signing.key"), filepath.Join(home, "planet")); err != nil {
		t.Fatal(err)
	}
	rc = httptest.NewRecorder()
	a.downloadPlanet(rc, httptest.NewRequest("GET", "/planet", nil))
	if rc.Code != 404 {
		t.Fatal("public endpoint followed a symlink")
	}
}
