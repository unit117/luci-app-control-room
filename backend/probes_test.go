package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptrace"
	"strings"
	"testing"
	"time"
)

func TestChecksDisabled(t *testing.T) {
	checks := runChecks(context.Background(), false, 7890, time.Second)
	names := []string{"DNS", "WAN", "Routed web", "Explicit proxy", "Disney+"}
	if len(checks) != len(names) {
		t.Fatalf("got %d checks", len(checks))
	}
	for i, c := range checks {
		if c.Name != names[i] || c.Status != "disabled" || c.MS+c.TTFB+c.Bytes != 0 {
			t.Errorf("unexpected disabled check %+v", c)
		}
	}
}

func TestChecksExpired(t *testing.T) {
	for _, port := range []int{0, -1, 65536, 7890} {
		// Expired before workers start. No resolver or dialer runs.
		for _, c := range runChecks(context.Background(), true, port, 0) {
			if c.Name == "Explicit proxy" && port != 7890 {
				if c.Status != "disabled" {
					t.Errorf("unexpected proxy result for port %d: %+v", port, c)
				}
			} else if c.Status != "failed" || c.Detail != "Timed out" {
				t.Errorf("unexpected expired result %+v", c)
			}
		}
	}
}

func TestProbeTransport(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://example.invalid:3128")
	direct := probeTransport(0, time.Second)
	if direct.Proxy != nil || !direct.DisableCompression || !direct.DisableKeepAlives ||
		direct.MaxResponseHeaderBytes != 16<<10 || direct.TLSClientConfig != nil {
		t.Fatal("expected a bounded fresh transport with default TLS verification and no proxy")
	}
	explicit := probeTransport(7890, time.Second)
	req, _ := http.NewRequest(http.MethodGet, webURL, nil)
	proxy, err := explicit.Proxy(req)
	if err != nil || proxy.String() != "http://127.0.0.1:7890" {
		t.Fatalf("unexpected proxy %v, %v", proxy, err)
	}
}

type probeRoundTrip func(*http.Request) (*http.Response, error)

func (f probeRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestCheckHTTPS(t *testing.T) {
	for _, tc := range []struct {
		name string
		code int
		want string
	}{
		{"Routed web", 204, "ok"},
		{"Routed web", 200, "failed"},
		{"Explicit proxy", 204, "ok"},
		{"Explicit proxy", 302, "failed"},
		{"Disney+", 206, "ok"},
		{"Disney+", 200, "ok"},
		{"Disney+", 301, "unknown"},
		{"Disney+", 403, "unknown"},
		{"Disney+", 503, "failed"},
	} {
		c := Check{Name: tc.name}
		calls := 0
		size := 2048
		if tc.code == http.StatusNoContent {
			size = 0
		}
		body := strings.NewReader(strings.Repeat("x", size))
		fake := probeRoundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.Method != "GET" || r.URL.User != nil || len(r.Cookies()) > 0 ||
				r.Header.Get("Authorization") != "" || r.Header.Get("Proxy-Authorization") != "" {
				t.Fatalf("unexpected request %v", r)
			}
			if tc.name == "Disney+" {
				if r.URL.String() != "https://www.disneyplus.com/" || r.Header.Get("Range") != "bytes=0-511" {
					t.Fatalf("unexpected site request %v", r)
				}
			} else if r.URL.String() != "https://cp.cloudflare.com/generate_204" {
				t.Fatalf("unexpected test URL %s", r.URL)
			}
			httptrace.ContextClientTrace(r.Context()).GotFirstResponseByte()
			return &http.Response{
				StatusCode: tc.code,
				Header:     http.Header{"Location": {"https://example.invalid/"}, "Set-Cookie": {"ignored=1"}},
				Body:       io.NopCloser(body),
			}, nil
		})
		err := checkHTTPS(context.Background(), &c, fake, time.Now())
		if err != nil || calls != 1 || c.Status != tc.want || c.TTFB < 1 ||
			c.Bytes != int64(min(512, size)) || body.Len() != max(0, size-512) || strings.Contains(c.Detail, "example.invalid") {
			t.Errorf("%s HTTP %d got %+v err=%v calls=%d", tc.name, tc.code, c, err, calls)
		}
		if tc.name == "Disney+" && !strings.Contains(c.Detail, "Region and playback unknown") {
			t.Errorf("missing Disney+ qualification: %s", c.Detail)
		}
	}
}

func TestProbeReadFailure(t *testing.T) {
	c := Check{Name: "Disney+"}
	fake := probeRoundTrip(func(*http.Request) (*http.Response, error) {
		body := io.MultiReader(strings.NewReader("data"), failedProbeReader{})
		return &http.Response{StatusCode: 200, Body: io.NopCloser(body)}, nil
	})
	err := checkHTTPS(context.Background(), &c, fake, time.Now())
	if !errors.Is(err, io.ErrUnexpectedEOF) || c.Bytes != 4 || c.Status == "ok" {
		t.Fatalf("unexpected partial result %+v, %v", c, err)
	}
}

type failedProbeReader struct{}

func (failedProbeReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }
