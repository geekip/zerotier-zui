package server

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func relativeToZUI(t *testing.T, path string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	rel, err := filepath.Rel(filepath.Dir(exe), path)
	if err != nil {
		t.Fatal(err)
	}
	return rel
}

func TestDiscoveryUsesExecutableDirectory(t *testing.T) {
	const installEnv = "ZUI_TEST_PORTABLE_INSTALL"
	if install := os.Getenv(installEnv); install != "" {
		store, err := openConfig(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		got := store.Snapshot().ZeroTier
		want := daemonConfig{ZtPath: filepath.Join(install, "zerotier-one"), ZtHome: filepath.Join(install, "one-data")}
		if got != want {
			t.Fatalf("discovered %+v, want %+v", got, want)
		}
		return
	}
	install := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// Launch a real copy so os.Executable resolves inside the portable installation.
	binary := filepath.Join(install, "zerotier-zui")
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, data, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(install, "zerotier-one"), nil, 0700); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(install, "one-data")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "local.conf"), []byte(`{"settings":{"primaryPort":19993}}`), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(binary, "-test.run=^TestDiscoveryUsesExecutableDirectory$")
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), installEnv+"="+install)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("portable startup: %s (%v)", out, err)
	}
}

func TestZeroTierHomeRecognition(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"empty", nil, false},
		{"runtime files only", map[string]string{"zerotier-one.pid": "1", "zerotier-one.port": "9993"}, false},
		{"first startup configuration", map[string]string{"local.conf": `{}`}, true},
		{"invalid local configuration", map[string]string{"local.conf": `{`}, false},
		{"invalid planet", map[string]string{"planet": "bad"}, false},
		{"damaged identity and valid configuration", map[string]string{"identity.secret": "bad", "local.conf": `{}`}, false},
		{"missing private identity", map[string]string{"identity.public": "old node", "local.conf": `{}`}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			for name, data := range tc.files {
				if err := os.WriteFile(filepath.Join(home, name), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if got := usableZeroTierHome(home); got != tc.want {
				t.Fatalf("usable home = %t, want %t", got, tc.want)
			}
		})
	}
}
