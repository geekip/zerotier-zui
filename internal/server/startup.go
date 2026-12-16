package server

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"sync"
	"syscall"
	"time"
)

const cliHelp = `zerotier-zui — manage a local ZeroTier One controller through the ZUI web interface

Usage:
  zerotier-zui [options]
  zerotier-zui version
  zerotier-zui help

Options:
  -data DIR       Use DIR for ZUI configuration and data (default: ./zui-data).
  -bind ADDRESS   Set and save the web listen address (default: read from config.json).
  -port PORT      Set and save the web port (1–65535; default: read from config.json).
  -reset-2fa      Clear two-factor authentication for a stopped instance and exit.
  -v, --version   Print the ZUI version and exit.
  -h, --help      Show this help and exit.

Examples:
  zerotier-zui
  zerotier-zui -data ./zui-data -bind 127.0.0.1 -port 8080
  zerotier-zui -data ./zui-data -reset-2fa`

// Run starts the ZUI service or runs the requested offline operation.
func Run() error {
	flags := flag.NewFlagSet("zerotier-zui", flag.ExitOnError)
	flags.Usage = func() { fmt.Fprintln(flags.Output(), cliHelp) }
	dir := flags.String("data", "./zui-data", "private ZUI data directory")
	port := flags.Int("port", 0, "set and save the web port")
	bind := flags.String("bind", "", "set and save the web listen address")
	reset := flags.Bool("reset-2fa", false, "clear the second factor in the stopped instance")
	var version, help bool
	flags.BoolVar(&version, "v", false, "print the ZUI version")
	flags.BoolVar(&version, "version", false, "print the ZUI version")
	flags.BoolVar(&help, "h", false, "show help")
	flags.BoolVar(&help, "help", false, "show help")
	args := os.Args[1:]
	if len(args) == 1 && (args[0] == "version" || args[0] == "help") {
		args = []string{"-" + args[0]}
	}
	flags.Parse(args)
	if flags.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q (see zerotier-zui -h)", flags.Arg(0))
	}
	if help {
		fmt.Println(cliHelp)
		return nil
	}
	if version {
		fmt.Println("zerotier-zui", zuiVersion)
		return nil
	}
	if *port < 0 || *port > 65535 {
		return errors.New("Web port must be between 1 and 65535")
	}

	if err := os.MkdirAll(*dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(*dir, "zui.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock ZUI data directory: %w", err)
	}
	a, err := openApp(*dir)
	if err != nil {
		return err
	}
	defer a.DB.Close()
	if *reset {
		return a.config.Update(func(c *diskConfig) {
			c.Security.Secret = ""
			c.Security.LastStep = -1
		})
	}
	cfg := a.config.Snapshot().Server
	stored := cfg
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "port":
			if *port != 0 {
				cfg.WebPort = *port
			}
		case "bind":
			cfg.Bind = *bind
		}
	})
	ln, err := net.Listen("tcp", net.JoinHostPort(cfg.Bind, strconv.Itoa(cfg.WebPort)))
	if err != nil {
		return err
	}
	if cfg != stored {
		if err = a.config.Update(func(c *diskConfig) { c.Server = cfg }); err != nil {
			ln.Close()
			return err
		}
	}
	a.ActivePort = cfg.WebPort
	action := make(chan bool, 1)
	var once sync.Once
	a.Shutdown = func(restart bool) { once.Do(func() { action <- restart }) }
	server := &http.Server{Handler: a.handler(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, IdleTimeout: 90 * time.Second}
	closed := make(chan error, 1)
	go func() { closed <- server.Serve(ln) }()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log.Printf("ZUI listening at http://%s", ln.Addr())
	var restart bool
	select {
	case restart = <-action:
	case <-ctx.Done():
	case err = <-closed:
		return err
	}
	deadline, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := server.Shutdown(deadline); err != nil {
		return err
	}
	if restart {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err := a.DB.Close(); err != nil {
			return err
		}
		// A Web restart reads the port just saved by the administrator.
		args := []string{os.Args[0], "-data", *dir}
		return syscall.Exec(exe, args, os.Environ())
	}
	return nil
}
