package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
)

type Check struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	MS     int64  `json:"ms"`
	TTFB   int64  `json:"ttfb"`
	Bytes  int64  `json:"bytes"`
}

const (
	webHost    = "cp.cloudflare.com"
	wanAddr    = "1.1.1.1:443"
	webURL     = "https://" + webHost + "/generate_204"
	disneyURL  = "https://www.disneyplus.com/"
	probeBytes = 512
)

func runChecks(ctx context.Context, enabled bool, proxyPort int, timeout time.Duration) []Check {
	checks := []Check{{Name: "DNS"}, {Name: "WAN"}, {Name: "Routed web"}, {Name: "Explicit proxy"}, {Name: "Disney+"}}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var wg sync.WaitGroup
	for i := range checks {
		c := &checks[i]
		if !enabled {
			c.Status, c.Detail = "disabled", "Active checks are off"
			continue
		}
		if c.Name == "Explicit proxy" && (proxyPort < 1 || proxyPort > 65535) {
			c.Status, c.Detail = "disabled", "Set a local HTTP proxy port"
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := time.Now()
			err := runProbe(ctx, c, proxyPort, timeout, start)
			c.MS = max(1, time.Since(start).Milliseconds())
			if err != nil {
				// Do not return error strings containing network or response data.
				c.Status, c.Detail = "failed", "Connection or response failed"
				if errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
					c.Detail = "Timed out"
				} else if c.Name == "DNS" {
					c.Detail = "Router lookup failed for " + webHost
				}
			}
		}()
	}
	wg.Wait()
	return checks
}

func runProbe(ctx context.Context, c *Check, proxyPort int, timeout time.Duration, start time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch c.Name {
	case "DNS":
		hosts, err := net.DefaultResolver.LookupHost(ctx, webHost)
		if err != nil {
			return err
		}
		if len(hosts) == 0 {
			return errors.New("no addresses")
		}
		c.Status, c.Detail = "ok", "Router resolved "+webHost
	case "WAN":
		conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", wanAddr)
		if err != nil {
			return err
		}
		conn.Close()
		c.Status, c.Detail = "ok", "TCP connected to "+wanAddr
	default:
		if c.Name != "Explicit proxy" {
			proxyPort = 0
		}
		return checkHTTPS(ctx, c, probeTransport(proxyPort, timeout), start)
	}
	return nil
}

func probeTransport(port int, timeout time.Duration) *http.Transport {
	// A fresh transport measures the handshake and ignores environment proxies.
	t := &http.Transport{
		DialContext:            (&net.Dialer{Timeout: timeout}).DialContext,
		TLSHandshakeTimeout:    timeout,
		ResponseHeaderTimeout:  timeout,
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 16 << 10,
	}
	if port != 0 {
		t.Proxy = http.ProxyURL(&url.URL{Scheme: "http", Host: "127.0.0.1:" + strconv.Itoa(port)})
	}
	return t
}

func checkHTTPS(ctx context.Context, c *Check, transport http.RoundTripper, start time.Time) error {
	disney := c.Name == "Disney+"
	target := webURL
	if disney {
		target = disneyURL
	}
	var first atomic.Int64
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		GotFirstResponseByte: func() {
			first.CompareAndSwap(0, max(1, time.Since(start).Milliseconds()))
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	if disney {
		req.Header.Set("Range", "bytes=0-"+strconv.Itoa(probeBytes-1))
	}
	// A single round trip never follows a redirect or records cookies.
	resp, err := transport.RoundTrip(req)
	c.TTFB = first.Load()
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	c.Bytes, err = io.Copy(io.Discard, io.LimitReader(resp.Body, probeBytes))
	if err != nil {
		return err
	}

	code := resp.StatusCode
	c.Status, c.Detail = "failed", "HTTP "+strconv.Itoa(code)
	if disney {
		c.Detail += " · Region and playback unknown"
		switch {
		case code == http.StatusOK || code == http.StatusPartialContent:
			c.Status = "ok"
			c.Detail = "Site reachable · " + c.Detail
		case code < 500:
			c.Status = "unknown"
		}
	} else if code == http.StatusNoContent {
		c.Status = "ok"
	} else {
		c.Detail += " · Expected 204"
	}
	return nil
}
