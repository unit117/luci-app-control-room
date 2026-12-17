package main

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"time"
)

type Event struct {
	At   int64  `json:"at"`
	Kind string `json:"kind"`
	Text string `json:"text"`
}
type Moment struct {
	At     int64   `json:"at"`
	ISP    string  `json:"isp"`
	Groups []Point `json:"groups"`
	Checks []Check `json:"checks"`
}
type Point struct {
	Name   string  `json:"name"`
	Server string  `json:"server"`
	Delay  int     `json:"delay"`
	Mbps   float64 `json:"mbps"`
}
type Status struct {
	Version   string   `json:"version"`
	Enabled   bool     `json:"enabled"`
	Interval  int      `json:"interval"`
	ISP       string   `json:"isp"`
	Autopilot string   `json:"autopilot"`
	CanSelect bool     `json:"canSelect"`
	CanRules  bool     `json:"canRules"`
	At        int64    `json:"at"`
	Core      string   `json:"core"`
	Error     string   `json:"error,omitempty"`
	Checks    []Check  `json:"checks"`
	Groups    []Group  `json:"groups"`
	Devices   []Device `json:"devices"`
	Policies  []Policy `json:"policies"`
	History   []Moment `json:"history"`
	Events    []Event  `json:"events"`
}

func emptyStatus() Status {
	return Status{Checks: []Check{}, Groups: []Group{}, Devices: []Device{}, Policies: []Policy{}, History: []Moment{}, Events: []Event{}}
}
func (s *Status) settings(c Config) {
	s.Version, s.Enabled, s.Interval, s.ISP, s.Autopilot, s.CanSelect, s.CanRules = version, c.Probes, c.Interval, c.ISP, c.Auto, c.CanSelect, c.CanRules
	if !c.Probes || !c.CanSelect {
		s.Autopilot = ""
	}
}
func (s *Status) event(kind, msg string) {
	s.Events = append(s.Events, Event{s.At, kind, msg})
	if len(s.Events) > 40 {
		s.Events = s.Events[1:]
	}
}
func (s *Status) record(previousError string) {
	m := Moment{s.At, s.ISP, []Point{}, append([]Check(nil), s.Checks...)}
	for i := range m.Checks {
		m.Checks[i].Detail = ""
	}
	var prev Moment
	if n := len(s.History); n > 0 {
		prev = s.History[n-1]
	}
	if previousError != s.Error {
		if s.Error != "" {
			s.event("controller", s.Error)
		} else {
			s.event("recovery", "Controller responding again")
		}
	}
	for _, c := range m.Checks {
		old := ""
		for _, p := range prev.Checks {
			if c.Name == p.Name {
				old = p.Status
			}
		}
		if c.Status != old && (c.Status == "failed" || c.Status == "ok" && old == "failed") {
			s.event("check", c.Name+" · "+c.Status)
		}
	}
	for _, g := range s.Groups {
		for _, p := range prev.Groups {
			if g.Name == p.Name && g.Server != p.Server {
				s.event("route", g.Name+" · "+p.Server+" → "+g.Server)
			}
		}
		delay := g.Delay
		// A stale or undated check is a gap, never evidence of another outage.
		if g.Checked <= 0 || s.At-g.Checked > 600 || g.Checked > s.At+30 {
			delay = -1
		}
		m.Groups = append(m.Groups, Point{g.Name, g.Server, delay, math.Round(g.Mbps*1000) / 1000})
	}
	s.History = append(s.History, m)
	if len(s.History) > 120 {
		s.History = s.History[1:]
	}
}

// Leave room for rpcd's JSON-to-blob expansion. Drop oldest points first.
func (s *Status) encode() []byte {
	for {
		b, _ := json.Marshal(s)
		if len(b) <= 128*1024 {
			return b
		}
		if len(s.History) > 1 {
			s.History = s.History[len(s.History)/8+1:]
			continue
		}
		for i := range s.Groups {
			s.Groups[i].Members = []string{}
		}
		s.CanSelect = false
		s.Error = "Large inventory. Selection list omitted."
		b, _ = json.Marshal(s)
		if len(b) <= 128*1024 {
			return b
		}
		return []byte(`{"error":"Inventory exceeds the local response limit."}`)
	}
}

type sampler struct {
	status Status
	counts counter
	pilot  pilot
}

func (m *sampler) sample(api Core, c Config) {
	ctx, stop := context.WithTimeout(context.Background(), time.Duration(c.Timeout+17)*time.Second)
	defer stop()
	s := &m.status
	s.settings(c)
	prev := s.Error
	s.At = time.Now().Unix()
	s.Core, s.Error = "", ""
	s.Groups, s.Devices = []Group{}, []Device{}
	var inv inventory
	var info struct{ Version string }
	var traffic struct{ Connections []connection }
	if api.request(ctx, "GET", "/version", nil, &info) != nil || info.Version == "" || api.request(ctx, "GET", "/proxies", nil, &inv) != nil || inv.Proxies == nil {
		s.Error = "Mihomo unavailable. Check the local port and secret file."
		m.counts = counter{}
	} else {
		s.Core = info.Version
		api.providers(ctx, inv)
		if api.request(ctx, "GET", "/connections", nil, &traffic) != nil {
			s.Error = "Connection counters unavailable."
			m.counts = counter{}
		}
		s.Groups, s.Devices = m.counts.observe(time.Now(), inv, traffic.Connections, dhcp())
		if s.Error != "" {
			m.counts = counter{}
		}
	}
	s.Checks = runChecks(ctx, c.Probes, c.ProxyPort, time.Duration(c.Timeout)*time.Second)
	s.record(prev)
	if c.Auto != "" && s.Error == "" && c.CanSelect && c.Probes && config() == c {
		m.pilot.tick(ctx, c, api, inv, s)
	} else {
		m.pilot.reason(-1)
	}
}
func monitor() error {
	guard, e := lock("sampler")
	if e != nil {
		return e
	}
	defer guard.Close()
	m := sampler{status: emptyStatus()}
	const state = runtimeDir + "/state"
	if data, err := os.ReadFile(state); err == nil {
		var old Status
		if json.Unmarshal(data, &old) == nil && old.Version == version {
			m.status = old
		}
	}
	var previous Config
	for {
		c := config()
		if c != previous {
			m.pilot = pilot{}
			m.counts = counter{}
			previous = c
		}
		api := controller(c)
		start := time.Now()
		m.sample(api, c)
		if e := atomicWrite(state, m.status.encode()); e != nil {
			return e
		}
		for time.Since(start) < time.Duration(c.Interval)*time.Second {
			time.Sleep(time.Second)
			if time.Since(start) >= 30*time.Second {
				if info, e := os.Stat(runtimeDir + "/refresh"); e == nil && info.ModTime().After(start) {
					break
				}
			}
		}
	}
}
