package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadOnlyLocalSample(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" {
			t.Error("unexpected write")
		}
		switch r.URL.Path {
		case "/version":
			w.Write([]byte(`{"version":"example"}`))
		case "/proxies":
			w.Write([]byte(`{"proxies":{"Video":{"type":"Selector","now":"Node","all":["Node","Second"]}}}`))
		case "/providers/proxies":
			w.Write([]byte(`{"providers":{"example":{"proxies":[{"name":"Node","history":[{"delay":85,"time":"2026-01-02T03:04:05Z"}]}]}}}`))
		case "/connections":
			w.Write([]byte(`{"connections":[{"id":"sample","chains":["Node","Video"],"download":850,"metadata":{"sourceIP":"192.168.1.2","host":"sensitive.example"}}]}`))
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer server.Close()
	c := parseConfig("")
	api := controller(c)
	api.url = server.URL
	api.secret = filepath.Join(t.TempDir(), "missing")
	m := sampler{status: emptyStatus()}
	m.sample(api, c)
	s := m.status
	if s.Error != "" || s.CanRules || s.CanSelect || s.Enabled || len(s.Groups) != 1 || s.Groups[0].Delay != 85 || len(s.Devices) != 1 || s.Groups[0].Active != 1 {
		t.Fatalf("invalid sample %+v", s)
	}
	if strings.Contains(string(s.encode()), "sensitive.example") {
		t.Fatal("host collected")
	}
	for _, check := range s.Checks {
		if check.Status != "disabled" {
			t.Fatal("unexpected checks")
		}
	}
}
func TestCounterSeparatesPriorRoutes(t *testing.T) {
	inv := inventory{map[string]Node{"Web": {Type: "Selector", Now: "Region"}, "Region": {Type: "URLTest", Now: "New"}}}
	conns := []connection{{ID: "a", Chains: []string{"New", "Region", "Web"}, Download: 4}, {ID: "b", Chains: []string{"Old", "Region", "Web"}}}
	var c counter
	now := time.Now()
	c.observe(now, inv, conns, nil)
	conns[0].Download += 125000
	conns[1].Download += 500000
	groups, _ := c.observe(now.Add(time.Second), inv, conns, nil)
	for _, g := range groups {
		if g.Active != 2 || g.Previous != 1 || g.Mbps != 1 {
			t.Errorf("%+v", g)
		}
	}
}
func TestRulesAreExplicitAndAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rules.yaml")
	inv := inventory{map[string]Node{"Office": {Now: "leaf"}}}
	for _, client := range []string{"fd00::1", "fd00:0::1"} {
		if r := updatePolicy(path, Args{Group: "Office", Client: client}, inv); r.Error != "" {
			t.Fatal(r)
		}
	}
	rows, e := readPolicy(path)
	if e != nil || len(rows) != 1 || rows[0].Client != "fd00::1" {
		t.Fatal(e, rows)
	}
	for _, raw := range []string{`{"client":"fd00::1"}`, `{"client":"fd00::1","group":null}`} {
		if _, ok := arguments([]byte(raw), "policy"); ok {
			t.Fatal("implicit deletion")
		}
	}
	if updatePolicy(path, Args{Group: "Office", Client: "203.0.113.1"}, inv).Error == "" || ruleName("office,'\n") {
		t.Fatal("unsafe rule")
	}
	os.WriteFile(path, []byte("existing file"), 0600)
	if updatePolicy(path, Args{Client: "fd00::1"}, inv).Error == "" {
		t.Fatal("overwrote unrelated file")
	}
}
func TestControllerRefusesRedirectAndInvalidSecretPermissions(t *testing.T) {
	hit := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/version" {
			hit = true
		}
		http.Redirect(w, r, "/other", 302)
	}))
	defer server.Close()
	api := controller(Config{})
	api.url = server.URL
	api.secret = filepath.Join(t.TempDir(), "secret")
	if api.request(context.Background(), "GET", "/version", nil, nil) == nil || hit {
		t.Fatal("redirect followed")
	}
	os.WriteFile(api.secret, nil, 0600)
	os.Chmod(api.secret, 0644)
	if api.request(context.Background(), "GET", "/other", nil, nil) == nil || hit {
		t.Fatal("open secret accepted")
	}
}
func TestControlSafety(t *testing.T) {
	if !leaf(Node{Type: "Vmess"}) || leaf(Node{Type: "Direct"}) || leaf(Node{Type: "Selector", Now: "A"}) {
		t.Fatal("bad proxy classification")
	}
	var p pilot
	if p.reason(0) != "" || p.reason(-1) != "" || p.reason(0) != "" || p.reason(0) == "" {
		t.Fatal("outage hysteresis")
	}
	if p.reason(850) != "" || p.reason(900) != "" || p.reason(750) == "" {
		t.Fatal("slow hysteresis")
	}
	var inv inventory
	json.Unmarshal([]byte(`{"proxies":{"Group":{"type":"Selector","now":"Leaf","all":["Leaf"],"history":[{"time":"2025-01-01T10:00:00Z","delay":12}]}}}`), &inv)
	if _, ms, _ := inv.resolve("Group"); ms != -1 {
		t.Fatal("inherited parent check")
	}
	if inv.permits("Group", "other") || inv.permits("GLOBAL", "Leaf") {
		t.Fatal("invalid choice")
	}
	c := parseConfig("controlroom.main.port='-1'\ncontrolroom.main.interval='0'\ncontrolroom.main.allow_select='0'\ncontrolroom.main.probes='1'")
	if c.Port != 9090 || c.Interval != 60 || !c.Probes || c.CanSelect {
		t.Fatal(c)
	}
}
func TestBoundedHistory(t *testing.T) {
	s := emptyStatus()
	s.Groups = []Group{{Name: "Web", Server: "node", Members: []string{strings.Repeat("x", 130*1024)}}}
	for i := range 160 {
		s.At = int64(i)
		s.record("")
	}
	if len(s.History) > 120 || len(s.encode()) > 128*1024 || s.CanSelect {
		t.Fatal("snapshot unbounded")
	}
}
