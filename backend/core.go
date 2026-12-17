package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode"
)

type Core struct {
	url, secret string
	client      *http.Client
}

var errCore = errors.New("controller unavailable")
var errTimeout = errors.New("probe timeout")

func (api Core) request(ctx context.Context, method, path string, body []byte, out any) error {
	r, e := http.NewRequestWithContext(ctx, method, api.url+path, bytes.NewReader(body))
	if e != nil {
		return errCore
	}
	if info, err := os.Lstat(api.secret); err == nil {
		if info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Size() > 4096 {
			return errCore
		}
		b, e := os.ReadFile(api.secret)
		if e != nil {
			return errCore
		}
		r.Header.Set("Authorization", "Bearer "+strings.TrimSpace(string(b)))
	} else if !os.IsNotExist(err) {
		return errCore
	}
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	res, e := api.client.Do(r)
	if e != nil {
		return errCore
	}
	defer res.Body.Close()
	if res.StatusCode == 504 || res.StatusCode == 408 {
		return errTimeout
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return errCore
	}
	if out != nil {
		return json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out)
	}
	return nil
}
func (api Core) choose(ctx context.Context, group, member string) bool {
	b, _ := json.Marshal(map[string]string{"name": member})
	return api.request(ctx, "PUT", "/proxies/"+url.PathEscape(group), b, nil) == nil
}

type Node struct {
	Type, Now string
	All       []string
	History   []struct {
		Time  time.Time
		Delay int
	}
}
type inventory struct{ Proxies map[string]Node }

func label(s string) bool {
	return s != "" && s != "." && s != ".." && len(s) <= 256 && !strings.ContainsAny(s, "/\\?#") && strings.IndexFunc(s, unicode.IsControl) < 0
}
func (g inventory) permits(group, member string) bool {
	n := g.Proxies[group]
	if !label(group) || member == "" || len(member) > 256 || strings.IndexFunc(member, unicode.IsControl) >= 0 || group == "GLOBAL" || group == member || n.Type != "Selector" {
		return false
	}
	for _, m := range n.All {
		if m == member {
			return true
		}
	}
	return false
}
func (g inventory) resolve(name string) (string, int, int64) {
	ms, at := -1, int64(0)
	for i := 0; i < 12; i++ {
		n := g.Proxies[name]
		if k := len(n.History); (n.Now == "" || n.Now == name) && k > 0 && n.History[k-1].Time.Unix() > 0 {
			ms, at = n.History[k-1].Delay, n.History[k-1].Time.Unix()
		}
		if n.Now == "" || n.Now == name {
			return name, ms, at
		}
		name = n.Now
	}
	return "", -1, 0
}

type connection struct {
	ID       string
	Chains   []string
	Download int64
	Metadata struct{ SourceIP string }
}
type Device struct {
	IP     string `json:"ip"`
	Name   string `json:"name"`
	Active int    `json:"active"`
	Group  string `json:"group"`
}
type Group struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Current  string   `json:"current"`
	Server   string   `json:"server"`
	Delay    int      `json:"delay"`
	Checked  int64    `json:"checked"`
	Members  []string `json:"members"`
	Active   int      `json:"active"`
	Previous int      `json:"previous"`
	Mbps     float64  `json:"mbps"`
}

func privateIP(s string) bool {
	ip, e := netip.ParseAddr(s)
	return e == nil && ip.Zone() == "" && ip.IsPrivate() && !ip.Is4In6()
}
func dhcp() map[string]string {
	names := map[string]string{}
	data, _ := os.ReadFile("/tmp/dhcp.leases")
	for _, row := range strings.Split(string(data), "\n") {
		f := strings.Fields(row)
		if len(f) >= 4 && f[3] != "*" && label(f[3]) {
			names[f[2]] = f[3]
		}
	}
	return names
}

type counter struct {
	at    time.Time
	bytes map[string]int64
}

func (c *counter) observe(now time.Time, g inventory, conns []connection, names map[string]string) ([]Group, []Device) {
	groups := []Group{}
	for name, n := range g.Proxies {
		if n.Now == "" || name == "GLOBAL" || !label(name) {
			continue
		}
		server, delay, checked := g.resolve(name)
		row := Group{Name: name, Type: n.Type, Current: n.Now, Server: server, Delay: delay, Checked: checked, Members: []string{}}
		if n.Type == "Selector" {
			for _, m := range n.All {
				if g.permits(name, m) {
					row.Members = append(row.Members, m)
				}
			}
		}
		groups = append(groups, row)
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i].Name < groups[j].Name })
	byName := map[string]*Group{}
	for i := range groups {
		byName[groups[i].Name] = &groups[i]
	}
	totals := map[string]map[string]int{}
	next := map[string]int64{}
	for _, v := range conns {
		if len(v.Chains) == 0 {
			continue
		}
		next[v.ID] = v.Download
		if ip := v.Metadata.SourceIP; privateIP(ip) {
			if totals[ip] == nil {
				totals[ip] = map[string]int{}
			}
			totals[ip][v.Chains[len(v.Chains)-1]]++
		}
		for _, name := range v.Chains {
			row := byName[name]
			if row == nil {
				continue
			}
			if row.Server != v.Chains[0] {
				row.Previous++
			} else if !c.at.IsZero() && now.After(c.at) {
				delta := v.Download - c.bytes[v.ID]
				if delta > 0 {
					row.Mbps += float64(delta) * 8 / now.Sub(c.at).Seconds() / 1e6
				}
			}
			row.Active++
		}
	}
	if c.at.IsZero() {
		for i := range groups {
			groups[i].Mbps = -1
		}
	}
	c.at, c.bytes = now, next
	devices := []Device{}
	for ip, hosts := range totals {
		d := Device{IP: ip, Name: names[ip]}
		maxN := 0
		for group, n := range hosts {
			d.Active += n
			if n > maxN || n == maxN && group < d.Group {
				maxN = n
				d.Group = group
			}
		}
		devices = append(devices, d)
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].IP < devices[j].IP })
	return groups, devices
}

// Subscription-only servers may be absent from /proxies. Use the actual
// server's last check instead of inheriting stale latency from a parent.
func (api Core) providers(ctx context.Context, g inventory) {
	var data struct {
		Providers map[string]struct {
			Proxies []struct {
				Name string
				Node
			}
		}
	}
	if api.request(ctx, "GET", "/providers/proxies", nil, &data) != nil {
		return
	}
	for _, pr := range data.Providers {
		for _, v := range pr.Proxies {
			if _, exists := g.Proxies[v.Name]; !exists && v.Now == "" {
				// Do not assume a provider-only node has a /proxies/<name>/delay route.
				v.Type = ""
				g.Proxies[v.Name] = v.Node
			}
		}
	}
}
