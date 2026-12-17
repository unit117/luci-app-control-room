package main

import (
	"context"
	"net/url"
	"os"
	"time"
)

// Optional automation is deliberately limited to one explicitly configured
// selector and verified leaf proxies. Never follow a group into DIRECT.
type pilot struct {
	current              string
	slow, failed, cursor int
	hold, last           time.Time
}

func leaf(n Node) bool {
	if n.Now != "" || len(n.All) > 0 {
		return false
	}
	switch n.Type {
	case "Shadowsocks", "ShadowsocksR", "Snell", "Vmess", "VLESS", "Vless", "Trojan", "WireGuard", "Hysteria", "Hysteria2", "Tuic", "Socks5", "Http", "VMess":
		return true
	}
	return false
}
func (api Core) delay(ctx context.Context, name string) int {
	path := "/proxies/" + url.PathEscape(name) + "/delay?timeout=2000&url=" + url.QueryEscape(webURL)
	var data struct{ Delay *int }
	if e := api.request(ctx, "GET", path, nil, &data); e != nil {
		if e == errTimeout {
			return 0
		}
		return -1
	}
	if data.Delay == nil || *data.Delay < 0 {
		return -1
	}
	if *data.Delay >= 2000 {
		return 0
	}
	return *data.Delay
}
func (p *pilot) reason(ms int) string {
	if ms == 0 {
		p.failed++
	} else {
		p.failed = 0
	}
	if ms >= 700 {
		p.slow++
	} else {
		p.slow = 0
	}
	if p.failed >= 2 {
		return "two timeouts"
	}
	if p.slow >= 3 {
		return "three slow checks"
	}
	return ""
}
func (p *pilot) tick(ctx context.Context, c Config, api Core, inv inventory, s *Status) {
	group := c.Auto
	g := inv.Proxies[group]
	now := time.Now()
	if !c.Probes || !c.CanSelect || !inv.permits(group, g.Now) || !leaf(inv.Proxies[g.Now]) || !label(g.Now) {
		p.reason(-1)
		return
	}
	if p.current != "" && g.Now != p.current {
		*p = pilot{hold: now.Add(30 * time.Minute), current: g.Now}
		s.event("manual", group+" · external change, holding for 30 minutes")
	}
	p.current = g.Now
	if now.Before(p.hold) || now.Sub(p.last) < time.Minute {
		return
	}
	if info, e := os.Stat(runtimeDir + "/manual"); e == nil && now.Sub(info.ModTime()) < 30*time.Minute {
		p.reason(-1)
		return
	}
	p.last = now
	ms := api.delay(ctx, g.Now)
	reason := p.reason(ms)
	if reason == "" {
		return
	}
	// Test at most one alternative per minute. Never try candidates by routing
	// clients through them. Recheck both the selector and admin switches.
	for i := 0; i < len(g.All); i++ {
		to := g.All[p.cursor%len(g.All)]
		p.cursor++
		if !label(to) || to == g.Now || !inv.permits(group, to) || !leaf(inv.Proxies[to]) {
			continue
		}
		d := api.delay(ctx, to)
		if d <= 0 || (ms > 0 && (d >= 700 || 2*d > ms)) {
			return
		}
		guard, e := lock("actions")
		if e != nil {
			return
		}
		defer guard.Close()
		if info, e := os.Stat(runtimeDir + "/manual"); e == nil && time.Since(info.ModTime()) < 30*time.Minute {
			return
		}
		if config() != c {
			return
		}
		var live inventory
		if api.request(ctx, "GET", "/proxies", nil, &live) != nil || live.Proxies[group].Now != g.Now || !live.permits(group, to) || !leaf(live.Proxies[to]) {
			return
		}
		if !api.choose(ctx, group, to) {
			s.event("failed", group+" · switch rejected")
			return
		}
		*p = pilot{current: to, hold: now.Add(10 * time.Minute)}
		s.event("autopilot", group+" · "+reason+", "+g.Now+" → "+to)
		// Move the status card to the new selection. Traffic counters and the
		// historical point belong to the snapshot before the move.
		for i := range s.Groups {
			row := &s.Groups[i]
			if row.Name == group {
				row.Current, row.Server, row.Delay, row.Checked = to, to, d, now.Unix()
				row.Mbps, row.Previous = -1, row.Active
			}
		}
		return
	}
}
