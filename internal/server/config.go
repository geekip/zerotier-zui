package server

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

type serverConfig struct {
	Title        string `json:"title"`
	Bind         string `json:"bind"`
	WebPort      int    `json:"web_port"`
	SessionHours int    `json:"session_hours"`
}

type daemonConfig struct {
	ZtPath string `json:"path,omitempty"`
	ZtHome string `json:"home,omitempty"`
}

type credentials struct {
	Password string `json:"password"`
	Secret   string `json:"totp_secret,omitempty"`
	LastStep int64  `json:"last_step"`
}

type diskConfig struct {
	Server   serverConfig `json:"server"`
	ZeroTier daemonConfig `json:"zerotier"`
	Security credentials  `json:"security"`
}

type configStore struct {
	mu         sync.RWMutex
	path       string
	installDir string
	data       diskConfig
	detected   daemonConfig
}

// A missing password is generated on first start. An explicitly empty password is invalid.
type configInput struct {
	Server   serverConfig `json:"server"`
	ZeroTier daemonConfig `json:"zerotier"`
	Security struct {
		Password *string `json:"password"`
		Secret   string  `json:"totp_secret"`
		LastStep int64   `json:"last_step"`
	} `json:"security"`
}

func (c diskConfig) validate() error {
	s := c.Server
	if strings.TrimSpace(s.Title) == "" || strings.TrimSpace(s.Bind) == "" || s.WebPort < 1 || s.WebPort > 65535 || s.SessionHours < 1 || s.SessionHours > 480 {
		return errors.New("invalid server title, bind, web_port or session_hours")
	}
	z := c.ZeroTier
	if (z.ZtPath != "" && strings.TrimSpace(z.ZtPath) == "") || (z.ZtHome != "" && strings.TrimSpace(z.ZtHome) == "") {
		return errors.New("ZeroTier paths cannot contain only whitespace")
	}
	if strings.TrimSpace(c.Security.Password) == "" {
		return errors.New("security.password must contain a non-whitespace character")
	}
	if c.Security.Secret != "" {
		key, err := secretEncoding.DecodeString(c.Security.Secret)
		if err != nil || len(key) != 20 {
			return errors.New("invalid totp_secret")
		}
	}
	if c.Security.LastStep < -1 {
		return errors.New("invalid last_step")
	}
	return nil
}

func openConfig(dir string) (*configStore, error) {
	path := filepath.Join(dir, "config.json")
	var input configInput
	input.Server = serverConfig{Title: "ZUI", Bind: "127.0.0.1", WebPort: 8080, SessionHours: 12}
	input.Security.LastStep = -1
	data, err := os.ReadFile(path)
	switch {
	case err == nil:
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		document := &input
		if err := dec.Decode(&document); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if document == nil || dec.Decode(new(any)) != io.EOF {
			return nil, fmt.Errorf("%s: expected one JSON object", path)
		}
	case !errors.Is(err, os.ErrNotExist):
		return nil, err
	}
	c := diskConfig{
		Server:   input.Server,
		ZeroTier: input.ZeroTier,
		Security: credentials{Secret: input.Security.Secret, LastStep: input.Security.LastStep},
	}
	if input.Security.Password != nil {
		c.Security.Password = *input.Security.Password
	} else {
		if c.Security.Secret != "" || c.Security.LastStep != -1 {
			return nil, fmt.Errorf("%s: set security.password for the configured second factor", path)
		}
		c.Security.Password = rand.Text()
	}
	if err := c.validate(); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	// Earlier releases wrote the system defaults into config.json even on portable installations.
	z := &c.ZeroTier
	autoPath := z.ZtPath == "" || (z.ZtPath == defaultZeroTierPath && !executableFile(z.ZtPath))
	autoHome := z.ZtHome == "" || (z.ZtHome == defaultZeroTierHome && !usableZeroTierHome(z.ZtHome))
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	installDir := filepath.Dir(exe)
	var detected daemonConfig
	if autoPath || autoHome {
		detected = detectZeroTier(installDir)
		if autoPath && detected.ZtPath != defaultZeroTierPath {
			z.ZtPath = ""
		}
		if autoHome && detected.ZtHome != defaultZeroTierHome {
			z.ZtHome = ""
		}
	}
	store := &configStore{path: path, installDir: installDir, data: c, detected: detected}
	if input.Security.Password == nil || c.ZeroTier != input.ZeroTier {
		if err := store.write(c); err != nil {
			return nil, err
		}
	} else if err := os.Chmod(path, 0600); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *configStore) Snapshot() diskConfig {
	s.mu.RLock()
	defer s.mu.RUnlock()
	c := s.data
	if c.ZeroTier.ZtPath == "" {
		c.ZeroTier.ZtPath = s.detected.ZtPath
	}
	if c.ZeroTier.ZtHome == "" {
		c.ZeroTier.ZtHome = s.detected.ZtHome
	}
	return c
}

func resolvePath(base, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(base, path)
}

func (c daemonConfig) resolved(installDir string) daemonConfig {
	return daemonConfig{
		ZtPath: resolvePath(installDir, c.ZtPath),
		ZtHome: resolvePath(installDir, c.ZtHome),
	}
}

func (s *configStore) daemonPaths() daemonConfig {
	return s.Snapshot().ZeroTier.resolved(s.installDir)
}

func (s *configStore) Update(change func(*diskConfig)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.data
	change(&next)
	if err := next.validate(); err != nil {
		return err
	}
	if err := s.write(next); err != nil {
		return err
	}
	s.data = next
	return nil
}

func (s *configStore) write(c diskConfig) error {
	dir := filepath.Dir(s.path)
	f, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	enc := json.NewEncoder(f)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), s.path)
}
