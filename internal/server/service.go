package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const defaultZtPort = 9993

type daemonStatus struct {
	Version string `json:"version"`
	Config  struct {
		Settings struct {
			PrimaryPort int `json:"primaryPort"`
		} `json:"settings"`
	} `json:"config"`
}

var localClient = &http.Client{
	Timeout:       4 * time.Second,
	Transport:     &http.Transport{Proxy: nil},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (a *App) zt(method, path string, input, output any) error {
	return daemonRequest(a.config.daemonPaths().ZtHome, method, path, input, output)
}

func daemonRequest(home, method, path string, input, output any) error {
	port, err := daemonPort(home)
	if err != nil {
		return &httpError{503, "ZeroTier listening port: " + err.Error()}
	}
	token, err := os.ReadFile(filepath.Join(home, "authtoken.secret"))
	if err != nil {
		return &httpError{503, "ZeroTier authentication token: " + err.Error()}
	}
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(port)+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("X-ZT1-Auth", strings.TrimSpace(string(token)))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := localClient.Do(req)
	if err != nil {
		return &httpError{503, "ZeroTier API: " + err.Error()}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		status := resp.StatusCode
		// The daemon token is independent of the administrator's web session.
		if status == 401 || status == 403 || status < 400 {
			status = 502
		}
		return &httpError{status, fmt.Sprintf("ZeroTier %s %s returned HTTP %d", method, path, resp.StatusCode)}
	}
	if output == nil || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(output); err != nil {
		return &httpError{502, "Invalid ZeroTier API response: " + err.Error()}
	}
	return nil
}

func daemonPort(home string) (int, error) {
	b, err := os.ReadFile(filepath.Join(home, "zerotier-one.port"))
	if err != nil {
		return 0, err
	}
	p, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || p < 1 || p > 65535 {
		return 0, errors.New("invalid zerotier-one.port")
	}
	return p, nil
}

// Keep unowned JSON fields as raw values, including large integers.
type localConf struct {
	root, settings map[string]json.RawMessage
	port           int
	original       []byte
}

func readLocalConf(home string) (localConf, error) {
	c := localConf{root: map[string]json.RawMessage{}, settings: map[string]json.RawMessage{}, port: defaultZtPort}
	b, err := os.ReadFile(filepath.Join(home, "local.conf"))
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	c.original = b
	if err := json.Unmarshal(b, &c.root); err != nil || c.root == nil {
		return c, errors.New("local.conf must contain a JSON object")
	}
	if data, ok := c.root["settings"]; ok {
		if err := json.Unmarshal(data, &c.settings); err != nil || c.settings == nil {
			return c, errors.New("local.conf settings must be a JSON object")
		}
	}
	if data, ok := c.settings["primaryPort"]; ok {
		if err := json.Unmarshal(data, &c.port); err != nil || c.port < 0 || c.port > 65535 {
			return c, errors.New("invalid local.conf settings.primaryPort")
		}
	}
	return c, nil
}

func (c localConf) withPort(port int) ([]byte, error) {
	c.settings["primaryPort"] = []byte(strconv.Itoa(port))
	obj, err := json.Marshal(c.settings)
	if err != nil {
		return nil, err
	}
	c.root["settings"] = obj
	return json.MarshalIndent(c.root, "", "  ")
}

// Publish only complete files in the target directory. Preserve existing ownership
// and permissions so a daemon running as a dedicated user can still read them.
func replaceFile(path string, data []byte, perm os.FileMode) error {
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if info != nil && !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".zui-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if info != nil {
		perm = info.Mode().Perm()
		if os.Geteuid() == 0 {
			st := info.Sys().(*syscall.Stat_t)
			if err := f.Chown(int(st.Uid), int(st.Gid)); err != nil {
				return err
			}
		}
	}
	if _, err = f.Write(data); err != nil {
		return err
	}
	if err = f.Chmod(perm); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

// A stale PID file must never turn an unrelated Linux process into a signal target.
func daemonPID(c daemonConfig) (int, error) {
	data, err := os.ReadFile(filepath.Join(c.ZtHome, "zerotier-one.pid"))
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 1 {
		return 0, errors.New("invalid zerotier-one.pid")
	}
	proc := "/proc/" + strconv.Itoa(pid)
	exe, err := os.Stat(proc + "/exe")
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	bin, err := os.Stat(c.ZtPath)
	if err != nil {
		return 0, err
	}
	if !os.SameFile(exe, bin) {
		return 0, errors.New("PID does not belong to the configured ZeroTier executable")
	}
	cmd, err := os.ReadFile(proc + "/cmdline")
	if err != nil {
		return 0, err
	}
	home := defaultZeroTierHome
	for _, arg := range strings.Split(string(bytes.TrimRight(cmd, "\x00")), "\x00")[1:] {
		if arg == "" || strings.HasPrefix(arg, "-") {
			continue
		}
		home = arg
		if !filepath.IsAbs(arg) {
			// Let Linux resolve ".." relative to the daemon's own working directory.
			home = proc + "/cwd/" + arg
		}
		break
	}
	actual, err := os.Stat(home)
	if err != nil {
		return 0, err
	}
	configured, err := os.Stat(c.ZtHome)
	if err != nil {
		return 0, err
	}
	if !os.SameFile(actual, configured) {
		return 0, errors.New("PID uses a different ZeroTier home directory")
	}
	return pid, nil
}

type settingsResponse struct {
	ZuiVersion    string `json:"zuiVersion"`
	Title         string `json:"title"`
	WebPort       int    `json:"webPort"`
	ActiveWebPort int    `json:"activeWebPort"`
	SessionHours  int    `json:"sessionHours"`
	ZtPath        string `json:"ztPath"`
	ZtHome        string `json:"ztHome"`
	ZtPort        int    `json:"ztPort"`
	ActiveZtPort  int    `json:"activeZtPort"`
	ZtVersion     string `json:"ztVersion"`
	ZtState       string `json:"ztState"`
	ZtError       string `json:"ztError"`
	ZtRunning     bool   `json:"ztRunning"`
	ZuiRunning    bool   `json:"zuiRunning"`
}

func (a *App) currentSettings() (settingsResponse, error) {
	config := a.config.Snapshot()
	s := settingsResponse{
		ZuiVersion:    zuiVersion,
		ZuiRunning:    true,
		Title:         config.Server.Title,
		WebPort:       config.Server.WebPort,
		ActiveWebPort: a.ActivePort,
		SessionHours:  config.Server.SessionHours,
		ZtPath:        config.ZeroTier.ZtPath,
		ZtHome:        config.ZeroTier.ZtHome,
	}
	c := config.ZeroTier.resolved(a.config.installDir)
	local, err := readLocalConf(c.ZtHome)
	s.ZtPort = local.port
	if err != nil {
		s.ZtError = err.Error()
	}
	var status daemonStatus
	if apiErr := daemonRequest(c.ZtHome, "GET", "/status", nil, &status); apiErr == nil {
		s.ZtRunning = true
		s.ZtState = "running"
		s.ZtVersion = status.Version
		s.ActiveZtPort = status.Config.Settings.PrimaryPort
		// A zero primaryPort requests an automatically selected listener.
		if s.ActiveZtPort == 0 {
			s.ActiveZtPort, err = daemonPort(c.ZtHome)
			if err != nil {
				return settingsResponse{}, err
			}
		}
	} else {
		pid, err := daemonPID(c)
		switch {
		case err != nil:
			s.ZtState = "unknown"
			s.ZtError = errors.Join(apiErr, err).Error()
		case pid != 0:
			s.ZtState = "running"
			s.ZtRunning = true
			s.ZtError = apiErr.Error()
		default:
			unit, unitErr := systemdState(c, 0)
			var responseErr *httpError
			if unitErr != nil || (unit != "" && unit != "inactive" && unit != "failed") || (errors.As(apiErr, &responseErr) && responseErr.Status != 503) {
				s.ZtState = "unknown"
				s.ZtError = errors.Join(apiErr, unitErr).Error()
			} else {
				s.ZtState = "stopped"
			}
		}
	}
	return s, nil
}

type settingsInput struct {
	Title        string `json:"title"`
	WebPort      int    `json:"webPort"`
	SessionHours int    `json:"sessionHours"`
	ZtPath       string `json:"ztPath"`
	ZtHome       string `json:"ztHome"`
	ZtPort       int    `json:"ztPort"`
}

func (a *App) putSettings(s settingsInput) error {
	s.Title = strings.TrimSpace(s.Title)
	if s.Title == "" || strings.TrimSpace(s.ZtPath) == "" || strings.TrimSpace(s.ZtHome) == "" || s.WebPort < 1 || s.WebPort > 65535 || s.SessionHours < 1 || s.SessionHours > 480 || s.ZtPort < 1 || s.ZtPort > 65535 {
		return &httpError{400, "Invalid page title, path, port or session duration"}
	}
	home := resolvePath(a.config.installDir, s.ZtHome)
	local, err := readLocalConf(home)
	if err != nil {
		return err
	}
	path := filepath.Join(home, "local.conf")
	portChanged := local.port != s.ZtPort
	if portChanged {
		changed, err := local.withPort(s.ZtPort)
		if err != nil {
			return err
		}
		if err = os.MkdirAll(home, 0700); err != nil {
			return err
		}
		if err = replaceFile(path, changed, 0644); err != nil {
			return err
		}
	}
	err = a.config.Update(func(c *diskConfig) {
		c.Server.Title = s.Title
		c.Server.WebPort = s.WebPort
		c.Server.SessionHours = s.SessionHours
		// The form also submits the displayed values when only the title or ports change.
		if c.ZeroTier.ZtPath != "" || s.ZtPath != a.config.detected.ZtPath {
			c.ZeroTier.ZtPath = s.ZtPath
		}
		if c.ZeroTier.ZtHome != "" || s.ZtHome != a.config.detected.ZtHome {
			c.ZeroTier.ZtHome = s.ZtHome
		}
	})
	if err != nil && portChanged {
		if local.original == nil {
			return errors.Join(err, os.Remove(path))
		}
		return errors.Join(err, replaceFile(path, local.original, 0644))
	}
	return err
}

// A running standalone daemon and an installed (but inactive) distro unit can
// coexist. Only issue systemctl actions against the unit that owns this instance.
func systemdState(c daemonConfig, pid int) (string, error) {
	if _, err := os.Stat("/run/systemd/system"); errors.Is(err, os.ErrNotExist) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	var unitPaths []string
	if pid != 0 {
		data, err := os.ReadFile(fmt.Sprintf("/proc/%d/cgroup", pid))
		if err != nil {
			return "", err
		}
		if !strings.Contains(string(data), "/zerotier-one.service\n") {
			return "", nil
		}
	} else {
		if filepath.Clean(c.ZtHome) != defaultZeroTierHome {
			return "", nil
		}
		exe, err := os.Stat(c.ZtPath)
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		for _, path := range []string{"/usr/bin/zerotier-one", defaultZeroTierPath} {
			installed, err := os.Stat(path)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return "", err
			}
			if os.SameFile(exe, installed) {
				unitPaths = append(unitPaths, path)
			}
		}
		if len(unitPaths) == 0 {
			return "", nil
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "systemctl", "show", "-p", "LoadState,ActiveState,ExecStart,MainPID", "zerotier-one.service").Output()
	if err != nil {
		return "", fmt.Errorf("inspect zerotier-one.service: %w", err)
	}
	properties := map[string]string{}
	for line := range strings.SplitSeq(string(out), "\n") {
		key, value, _ := strings.Cut(line, "=")
		properties[key] = value
	}
	if properties["LoadState"] != "loaded" {
		return "", nil
	}
	if pid != 0 {
		if properties["MainPID"] != strconv.Itoa(pid) {
			return "", errors.New("systemd and the ZeroTier PID file identify different processes")
		}
	} else {
		start := properties["ExecStart"]
		for _, path := range unitPaths {
			if strings.HasPrefix(start, "{ path="+path+" ; argv[]="+path+" ;") && strings.Count(start, "argv[]=") == 1 {
				return properties["ActiveState"], nil
			}
		}
		return "", errors.New("cannot verify the configured ZeroTier home against the systemd unit override")
	}
	return properties["ActiveState"], nil
}

func waitDaemon(c daemonConfig, running bool) error {
	deadline := time.Now().Add(15 * time.Second)
	for {
		if running {
			var status daemonStatus
			err := daemonRequest(c.ZtHome, "GET", "/status", nil, &status)
			if err == nil {
				return nil
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("ZeroTier did not become ready: %w", err)
			}
		} else {
			pid, err := daemonPID(c)
			if err != nil {
				return err
			}
			if pid == 0 {
				return nil
			}
			if time.Now().After(deadline) {
				return errors.New("ZeroTier did not stop before the timeout")
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func controlDaemon(c daemonConfig, action string) error {
	if action != "start" && action != "stop" && action != "restart" {
		return &httpError{400, "Unknown ZeroTier action"}
	}
	pid, err := daemonPID(c)
	if err != nil {
		return err
	}
	unit, err := systemdState(c, pid)
	if err != nil {
		return err
	}
	if unit != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		b, err := exec.CommandContext(ctx, "systemctl", action, "zerotier-one.service").CombinedOutput()
		if err != nil {
			return fmt.Errorf("systemctl %s: %w: %s", action, err, strings.TrimSpace(string(b)))
		}
		return waitDaemon(c, action != "stop")
	}
	if pid == 0 {
		var status daemonStatus
		if daemonRequest(c.ZtHome, "GET", "/status", nil, &status) == nil {
			return errors.New("ZeroTier API is running but its PID could not be verified")
		}
	}
	if pid != 0 && action != "start" {
		p, err := os.FindProcess(pid)
		if err != nil {
			return err
		}
		defer p.Release()
		verified, err := daemonPID(c)
		if err != nil {
			return err
		}
		if verified != pid {
			return errors.New("ZeroTier PID changed before stopping")
		}
		if err = p.Signal(syscall.SIGTERM); err != nil {
			return err
		}
		if err = waitDaemon(c, false); err != nil {
			return err
		}
	}
	if action == "stop" {
		return nil
	}
	if action == "start" && pid != 0 {
		return waitDaemon(c, true)
	}
	cmd := exec.Command(c.ZtPath, c.ZtHome)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err = cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var status daemonStatus
		err := daemonRequest(c.ZtHome, "GET", "/status", nil, &status)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("ZeroTier did not become ready: %w", err)
		}
		select {
		case e := <-exited:
			return fmt.Errorf("ZeroTier exited during startup: %v", e)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (a *App) sendSettings(w http.ResponseWriter) {
	s, err := a.currentSettings()
	if err != nil {
		fail(w, err)
		return
	}
	if s.ZtError != "" {
		lines := strings.Split(s.ZtError, "\n") // The API and process checks can both fail.
		for i, line := range lines {
			lines[i] = localizedText(w, line)
		}
		s.ZtError = strings.Join(lines, "\n")
	}
	send(w, 200, s)
}

func (a *App) registerServices(m *http.ServeMux) {
	m.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) { a.sendSettings(w) })
	m.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var s settingsInput
		if !decode(w, r, &s) {
			return
		}
		a.serviceMu.Lock()
		defer a.serviceMu.Unlock()
		if err := a.putSettings(s); err != nil {
			fail(w, err)
			return
		}
		a.sendSettings(w)
	})
	m.HandleFunc("POST /api/services/zerotier/{action}", func(w http.ResponseWriter, r *http.Request) {
		a.serviceMu.Lock()
		defer a.serviceMu.Unlock()
		if err := controlDaemon(a.config.daemonPaths(), r.PathValue("action")); err != nil {
			fail(w, err)
			return
		}
		a.sendSettings(w)
	})
	m.HandleFunc("POST /api/services/zui/{action}", func(w http.ResponseWriter, r *http.Request) {
		action := r.PathValue("action")
		if action != "stop" && action != "restart" {
			fail(w, &httpError{400, "Unknown ZUI action"})
			return
		}
		send(w, 202, map[string]bool{"accepted": true})
		a.Shutdown(action == "restart")
	})
	a.registerPlanet(m)
}
