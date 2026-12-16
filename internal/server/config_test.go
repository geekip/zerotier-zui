package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestConfigFileInitializationAndUpdates(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"server":{"title":"Private console","web_port":18443},"zerotier":{"home":"/srv/zt"}}`), 0644); err != nil {
		t.Fatal(err)
	}
	store, err := openConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	initial := store.Snapshot()
	detected := detectZeroTier(store.installDir)
	if initial.Server.Title != "Private console" || initial.Server.WebPort != 18443 || initial.Server.SessionHours != 12 ||
		initial.ZeroTier.ZtHome != "/srv/zt" || initial.ZeroTier.ZtPath != detected.ZtPath || initial.Server.Bind != "127.0.0.1" {
		t.Fatal("handwritten config or defaults were not applied")
	}
	if initial.Security.Password == "" {
		t.Fatal("missing generated management password")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var saved struct {
		Security struct {
			Password string `json:"password"`
		} `json:"security"`
	}
	if err := json.Unmarshal(b, &saved); err != nil || saved.Security.Password != initial.Security.Password {
		t.Fatal("config.json does not contain the generated management password", err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("config.json is not private", err)
	}
	var group sync.WaitGroup
	for range 8 {
		group.Go(func() {
			if err := store.Update(func(c *diskConfig) { c.Server.SessionHours++ }); err != nil {
				t.Error(err)
			}
		})
		group.Go(func() {
			if err := store.Update(func(c *diskConfig) { c.Security.LastStep++ }); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
	cfg := store.Snapshot()
	if cfg.Server.SessionHours != 20 || cfg.Security.LastStep != 7 {
		t.Fatal("concurrent updates were lost")
	}
	reopened, err := openConfig(dir)
	if err != nil || !reflect.DeepEqual(cfg, reopened.Snapshot()) {
		t.Fatal("config did not survive reopening", err)
	}

	// A failed file replacement must leave both the running settings and the last valid file usable.
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	if err := store.Update(func(c *diskConfig) { c.Server.Title = "unsaved" }); err == nil {
		t.Fatal("overwrote a directory")
	}
	if !reflect.DeepEqual(cfg, store.Snapshot()) {
		t.Fatal("published settings whose write failed")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	reopened, err = openConfig(dir)
	if err != nil || !reflect.DeepEqual(cfg, reopened.Snapshot()) {
		t.Fatal("last valid config changed", err)
	}
}

func TestSettingsSavePreservesZeroTierDiscovery(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"zerotier":{"home":""}}`), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := openApp(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer a.DB.Close()
	cfg := a.config.Snapshot()
	// Use an isolated home for the settings API's local.conf access.
	home := t.TempDir()
	a.config.detected.ZtHome = home
	form := settingsInput{Title: "Another title", WebPort: cfg.Server.WebPort, SessionHours: cfg.Server.SessionHours,
		ZtPath: cfg.ZeroTier.ZtPath, ZtHome: home, ZtPort: 9993}
	formPath := filepath.Join(dir, "manual", "zerotier-one")
	const portablePath = "./bin/zerotier-one"
	portableHome := relativeToZUI(t, home)
	for _, test := range []struct {
		submit, want daemonConfig
	}{
		{daemonConfig{form.ZtPath, home}, daemonConfig{}},
		{daemonConfig{formPath, home}, daemonConfig{ZtPath: formPath}},
		{daemonConfig{formPath, dir}, daemonConfig{ZtPath: formPath, ZtHome: dir}},
		{daemonConfig{portablePath, dir}, daemonConfig{ZtPath: portablePath, ZtHome: dir}},
		{daemonConfig{formPath, portableHome}, daemonConfig{ZtPath: formPath, ZtHome: portableHome}},
		{daemonConfig{portablePath, portableHome}, daemonConfig{ZtPath: portablePath, ZtHome: portableHome}},
	} {
		form.ZtPath, form.ZtHome = test.submit.ZtPath, test.submit.ZtHome
		if err := a.putSettings(form); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var saved diskConfig
		if err := json.Unmarshal(b, &saved); err != nil || saved.ZeroTier != test.want {
			t.Fatalf("saved overrides: %+v, want %+v (%v)", saved.ZeroTier, test.want, err)
		}
		got, err := a.currentSettings()
		if err != nil || got.ZtPath != test.submit.ZtPath || got.ZtHome != test.submit.ZtHome {
			t.Fatalf("displayed paths: %q %q, want %+v (%v)", got.ZtPath, got.ZtHome, test.submit, err)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "local.conf"), []byte(`{"settings":{"primaryPort":19993}}`), 0600); err != nil {
		t.Fatal(err)
	}
	a.config, err = openConfig(dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := a.currentSettings()
	if err != nil || got.ZtPath != portablePath || got.ZtHome != portableHome || got.ZtPort != 19993 {
		t.Fatalf("manual paths or ZeroTier port lost on restart: %+v (%v)", got, err)
	}
}

func TestInvalidConfigNotReplaced(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	for _, input := range []string{
		"null", "{} {}", `{"server":{"unknown":2}}`, `{"server":{"session_hours":-1}}`,
		`{"security":{"password":" "}}`, `{"security":{"password":""}}`,
		`{"security":{"totp_secret":"JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"}}`,
	} {
		if err := os.WriteFile(path, []byte(input), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := openConfig(dir); err == nil || !strings.Contains(err.Error(), "config.json") {
			t.Fatalf("expected a config error for %s, got %v", input, err)
		}
		content, err := os.ReadFile(path)
		if err != nil || string(content) != input {
			t.Fatal("invalid config file was overwritten", err)
		}
	}
}
