package main

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// proxyFor starts the proxy with an allowlist of 127.0.0.1 and the port of
// the target server.
func proxyFor(t *testing.T, target *httptest.Server) *http.Client {
	t.Helper()
	u, _ := url.Parse(target.URL)
	p := httptest.NewServer(newProxy("127.0.0.1", u.Port()))
	t.Cleanup(p.Close)
	pu, _ := url.Parse(p.URL)
	transport := target.Client().Transport.(*http.Transport).Clone()
	transport.Proxy = http.ProxyURL(pu)
	return &http.Client{Transport: transport}
}

func hello() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "hello") })
}

func TestProxyTunnelsAndForwardsToAllowedHosts(t *testing.T) {
	for name, target := range map[string]*httptest.Server{
		"CONNECT": httptest.NewTLSServer(hello()),
		"HTTP":    httptest.NewServer(hello()),
	} {
		t.Run(name, func(t *testing.T) {
			defer target.Close()
			res, err := proxyFor(t, target).Get(target.URL)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(res.Body)
			res.Body.Close()
			if res.StatusCode != 200 || string(body) != "hello" {
				t.Fatalf("got %d %q", res.StatusCode, body)
			}
		})
	}
}

func TestProxyRefusesOtherHostsAndPorts(t *testing.T) {
	target := httptest.NewTLSServer(hello())
	defer target.Close()
	client := proxyFor(t, target)
	_, port, _ := net.SplitHostPort(target.Listener.Addr().String())
	for _, u := range []string{
		"https://localhost:" + port, // same server, but the name is not on the list
		"https://127.0.0.1:1",       // allowed host, other port
		"http://localhost:" + port,
	} {
		res, err := client.Get(u)
		if err != nil {
			// A refused CONNECT is an error of the client.
			if !strings.Contains(err.Error(), "Forbidden") {
				t.Errorf("%s: %v, want Forbidden", u, err)
			}
			continue
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("%s: got %d, want 403", u, res.StatusCode)
		}
	}
}

func TestAllowedMatchesNamesWithoutCaseAndTrailingDot(t *testing.T) {
	p := newProxy(" API.boot.dev ,1.1.1.1", "443")
	for hostport, want := range map[string]bool{
		"api.boot.dev:443":      true,
		"API.BOOT.DEV.:443":     true,
		"1.1.1.1:443":           true,
		"api.boot.dev:80":       false,
		"evil.api.boot.dev:443": false,
		"boot.dev:443":          false,
		"api.boot.dev":          false,
	} {
		if got := p.allowed(hostport); got != want {
			t.Errorf("allowed(%q) = %v, want %v", hostport, got, want)
		}
	}
}
