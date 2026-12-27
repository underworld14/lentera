// Command lentera-proxy is the egress proxy of the network sandbox
// (LEN-071). It is the only way out of the internal Docker network. It
// tunnels CONNECT and forwards plain HTTP only to the hosts and ports on its
// allowlist. It uses only the standard library, so the image build needs no
// module download.
package main

import (
	"flag"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"strings"
	"time"
)

// tunnelTime is the longest life of one connection. A sandbox run stops
// after a few seconds, so a longer connection is a leftover.
const tunnelTime = 2 * time.Minute

func main() {
	listen := flag.String("listen", ":3128", "address to listen on")
	allow := flag.String("allow", "", "comma-separated hosts that runs can reach")
	ports := flag.String("ports", "443,80", "comma-separated ports that runs can reach")
	mock := flag.String("mock", "", "host that the proxy answers with the mock of the HTTP clients API")
	mockSeed := flag.String("mock-seed", "/opt/lentera/helpers/learn-http-seed.json", "seed data of the mock")
	mockTLS := flag.String("mock-tls", "/opt/lentera/proxy", "folder with tls.crt and tls.key of the mock host")
	genTLSDir := flag.String("gen-tls", "", "make a CA and a certificate for -mock in this folder, then stop")
	flag.Parse()
	if *genTLSDir != "" {
		if err := genTLS(*genTLSDir, *mock); err != nil {
			log.Fatal(err)
		}
		return
	}
	// The runner reads stdout with docker logs to see that the port is open.
	log.SetOutput(os.Stdout)
	p := newProxy(*allow, *ports)
	if len(p.hosts) == 0 {
		log.Fatal("lentera-proxy: the allowlist is empty")
	}
	if *mock != "" {
		// Without the seed data (an image built without materials/), the
		// proxy still runs and the mock host is not reachable.
		m, err := newLearnHTTP(*mock, *mockSeed, *mockTLS)
		if err != nil {
			log.Printf("lentera-proxy: no mock for %s: %v", *mock, err)
		} else {
			p.mock = m
		}
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("lentera-proxy: listen %s, allow %s, ports %s", *listen, *allow, *ports)
	srv := &http.Server{Handler: p, ReadHeaderTimeout: 10 * time.Second}
	log.Fatal(srv.Serve(ln))
}

type proxy struct {
	hosts map[string]bool
	ports map[string]bool
	fwd   *httputil.ReverseProxy
	mock  *learnHTTP
}

func newProxy(hosts, ports string) *proxy {
	p := &proxy{hosts: set(hosts), ports: set(ports)}
	transport := &http.Transport{
		// Never chain to another proxy from the environment.
		Proxy:                 nil,
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
		ResponseHeaderTimeout: 30 * time.Second,
	}
	p.fwd = &httputil.ReverseProxy{
		Rewrite:   func(r *httputil.ProxyRequest) { r.Out.URL = r.In.URL },
		Transport: transport,
	}
	return p
}

func set(list string) map[string]bool {
	m := map[string]bool{}
	for _, s := range strings.Split(list, ",") {
		if s = normalHost(s); s != "" {
			m[s] = true
		}
	}
	return m
}

func normalHost(h string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(h)), ".")
}

// allowed tells if a run can reach host:port.
func (p *proxy) allowed(hostport string) bool {
	host, port, err := net.SplitHostPort(hostport)
	if err != nil {
		return false
	}
	return p.hosts[normalHost(host)] && p.ports[port]
}

func (p *proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	target := r.Host
	if r.Method != http.MethodConnect {
		if r.URL.Scheme != "http" || r.URL.Host == "" {
			http.Error(w, "lentera-proxy: send an absolute http URL or CONNECT", http.StatusBadRequest)
			return
		}
		target = r.URL.Host
		if r.URL.Port() == "" {
			target = net.JoinHostPort(r.URL.Hostname(), "80")
		}
	}
	if p.mock.serves(target) {
		log.Printf("mock %s %s", r.Method, target)
		if r.Method == http.MethodConnect {
			p.mock.tunnel(w)
		} else {
			p.mock.ServeHTTP(w, r)
		}
		return
	}
	if !p.allowed(target) {
		log.Printf("deny %s %s", r.Method, target)
		http.Error(w, "lentera-proxy: "+target+" is not on the allowlist of the sandbox", http.StatusForbidden)
		return
	}
	log.Printf("allow %s %s", r.Method, target)
	if r.Method == http.MethodConnect {
		p.tunnel(w, target)
		return
	}
	p.fwd.ServeHTTP(w, r)
}

func (p *proxy) tunnel(w http.ResponseWriter, target string) {
	up, err := net.DialTimeout("tcp", target, 10*time.Second)
	if err != nil {
		http.Error(w, "lentera-proxy: "+err.Error(), http.StatusBadGateway)
		return
	}
	defer up.Close()
	conn, buf, err := http.NewResponseController(w).Hijack()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer conn.Close()
	deadline := time.Now().Add(tunnelTime)
	_ = conn.SetDeadline(deadline)
	_ = up.SetDeadline(deadline)
	if _, err := io.WriteString(conn, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		// The client can send TLS bytes right after CONNECT; buf has them.
		_, _ = io.Copy(up, buf.Reader)
		done <- struct{}{}
	}()
	go func() {
		_, _ = io.Copy(conn, up)
		done <- struct{}{}
	}()
	<-done
}
