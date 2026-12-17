// Control Room is an rpcd executable and a local sampler. It does not listen
// on a network port. Only the sampler performs external checks.
package main

import (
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

const version = "2.0.0-rc1"
const methods = `{"status":{},"refresh":{},"select":{"group":"str","member":"str"},"policy":{"client":"str","group":"str"}}`
const runtimeDir = "/var/run/controlroom"
const confDir = "/etc/controlroom"

type Config struct {
	Port, Interval, Timeout, ProxyPort int
	Probes, CanSelect, CanRules        bool
	ISP, Auto                          string
}

func config() Config {
	data, err := exec.Command("/sbin/uci", "-q", "show", "controlroom.main").Output()
	if err != nil {
		data = nil
	}
	return parseConfig(string(data))
}
func parseConfig(raw string) Config {
	opt := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, "=")
		if ok && strings.HasPrefix(key, "controlroom.main.") {
			opt[strings.TrimPrefix(key, "controlroom.main.")] = strings.Trim(value, "'")
		}
	}
	num := func(k string, def, min, max int) int {
		n, e := strconv.Atoi(opt[k])
		if e != nil || n < min || n > max {
			return def
		}
		return n
	}
	return Config{Port: num("port", 9090, 1, 65535), Interval: num("interval", 60, 30, 3600), Timeout: num("timeout", 6, 2, 12), ProxyPort: num("proxy_port", 0, 1, 65535), Probes: opt["probes"] == "1", CanSelect: opt["allow_select"] == "1", CanRules: opt["allow_rules"] == "1", ISP: opt["isp"], Auto: opt["autopilot"]}
}

func privateDir(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	d, err := os.Lstat(dir)
	if err != nil || !d.IsDir() || d.Mode().Perm()&0022 != 0 || d.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return errors.New("unsafe directory")
	}
	return nil
}
func atomicWrite(path string, b []byte) error {
	dir := filepath.Dir(path)
	if e := privateDir(dir); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".next-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	closeErr := f.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), path)
}
func lock(name string) (*os.File, error) {
	if e := privateDir(runtimeDir); e != nil {
		return nil, e
	}
	f, e := os.OpenFile(filepath.Join(runtimeDir, name), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, e
	}
	return f, nil
}

type Args struct{ Group, Member, Client string }
type Result struct {
	Message string `json:"message,omitempty"`
	Error   string `json:"error,omitempty"`
}

func problem(s string) Result { return Result{Error: s} }
func call(method string, arg Args, c Config) any {
	if method == "status" {
		var s Status
		data, e := os.ReadFile(runtimeDir + "/state")
		if e != nil || json.Unmarshal(data, &s) != nil {
			s = emptyStatus()
			s.Error = "Waiting for the local monitor. Check the controlroom service."
		}
		if s.At > 0 && time.Now().Unix()-s.At > int64(2*c.Interval+20) {
			s.Error = "Monitor data is stale. Check the controlroom service."
		}
		limited := s.Error == "Large inventory. Selection list omitted."
		s.settings(c)
		if limited {
			s.CanSelect = false
		}
		p, e := readPolicy(confDir + "/rules.yaml")
		if e != nil {
			s.CanRules = false
			s.Error = "Invalid policy fragment. Check rules.yaml."
		} else {
			s.Policies = p
		}
		return json.RawMessage(s.encode())
	}
	guard, err := lock("actions")
	if err != nil {
		return problem("Busy. Try again shortly.")
	}
	defer guard.Close()
	switch method {
	case "refresh":
		path := runtimeDir + "/refresh"
		if info, e := os.Stat(path); e == nil && time.Since(info.ModTime()) < 30*time.Second {
			return problem("Wait 30 seconds before another refresh.")
		}
		if atomicWrite(path, []byte("sample")) != nil {
			return problem("Could not request a sample.")
		}
		return Result{Message: "Sample queued."}
	case "select", "policy":
		if method == "select" && !c.CanSelect || method == "policy" && !c.CanRules {
			return problem("This action is disabled in UCI.")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		api := controller(c)
		var g inventory
		if method == "select" || arg.Group != "" {
			if api.request(ctx, "GET", "/proxies", nil, &g) != nil {
				return problem("Cannot verify current groups.")
			}
		}
		if method == "policy" {
			return updatePolicy(confDir+"/rules.yaml", arg, g)
		}
		if !g.permits(arg.Group, arg.Member) {
			return problem("Choose a valid selector and member.")
		}
		// Set a durable-in-RAM hold before the write. A subsequent sampler tick
		// must respect a manual selection even if the group was already selected.
		if arg.Group == c.Auto && atomicWrite(runtimeDir+"/manual", []byte(arg.Group)) != nil {
			return problem("Cannot preserve manual override.")
		}
		if !api.choose(ctx, arg.Group, arg.Member) {
			return problem("Mihomo rejected the selection.")
		}
		return Result{Message: "Selected for new connections."}
	}
	return problem("Unknown action.")
}
func arguments(raw []byte, method string) (Args, bool) {
	var a Args
	if len(raw) == 0 {
		return a, method == "refresh" || method == "status"
	}
	var fields map[string]*string
	if method == "policy" {
		if json.Unmarshal(raw, &fields) != nil || fields["group"] == nil || fields["client"] == nil {
			return a, false
		}
		return Args{Group: *fields["group"], Client: *fields["client"]}, true
	}
	err := json.Unmarshal(raw, &a)
	return a, err == nil
}
func main() {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "list":
			fmt.Println(methods)
			return
		case "monitor":
			if err := monitor(); err != nil {
				fmt.Fprintln(os.Stderr, "Monitor stopped. Check local service and storage.")
				os.Exit(1)
			}
			return
		}
	}
	if len(os.Args) != 3 || os.Args[1] != "call" {
		os.Exit(2)
	}
	raw, err := io.ReadAll(io.LimitReader(os.Stdin, 8193))
	arg, ok := arguments(raw, os.Args[2])
	if err != nil || len(raw) > 8192 || !ok {
		json.NewEncoder(os.Stdout).Encode(problem("Invalid input."))
		return
	}
	json.NewEncoder(os.Stdout).Encode(call(os.Args[2], arg, config()))
}

func controller(c Config) Core {
	return Core{url: "http://127.0.0.1:" + strconv.Itoa(c.Port), secret: confDir + "/secret", client: &http.Client{
		Timeout: 2500 * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32768},
	}}
}
