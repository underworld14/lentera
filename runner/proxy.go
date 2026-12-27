package runner

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// DefaultAllow is the allowlist of the network sandbox: the hosts that our
// HTTP clients lessons call (LEN-071). SANDBOX_ALLOW replaces it.
const DefaultAllow = MockHost + ",1.1.1.1"

// MockHost is the host of the mock API of the HTTP clients lessons
// (LEN-084). The proxy answers it itself, so it needs no internet.
const MockHost = "api.lentera.test"

// proxyPort is the port of lentera-proxy in its container.
const proxyPort = "3128"

// Proxy is the egress proxy of the network sandbox (LEN-071). It runs the
// lentera-proxy program of the runner image in its own container. The
// container is on the internal network of the network sandbox and on the
// default bridge, so it is the only way out of the internal network. It
// lets runs reach only the hosts on Allow, on port 443 or 80.
type Proxy struct {
	Binary    string // default "docker"
	Image     string // default "lentera-runner:latest"
	Container string // default "lentera-proxy"
	Network   string // the internal network, default "lentera-internal"
	Allow     []string

	mu sync.Mutex
}

func (p *Proxy) image() string     { return or(p.Image, "lentera-runner:latest") }
func (p *Proxy) container() string { return or(p.Container, "lentera-proxy") }
func (p *Proxy) network() string   { return or(p.Network, "lentera-internal") }

func (p *Proxy) allow() string {
	var hosts []string
	for _, h := range p.Allow {
		if h = strings.ToLower(strings.TrimSpace(h)); h != "" {
			hosts = append(hosts, h)
		}
	}
	return strings.Join(hosts, ",")
}

// URL is the proxy address in the internal network.
func (p *Proxy) URL() string { return "http://" + p.container() + ":" + proxyPort }

// Env is the environment of the network sandbox. Go, Python and curl read
// the proxy variables. Node reads them only with NODE_USE_ENV_PROXY=1.
func (p *Proxy) Env() []string {
	u := p.URL()
	local := "localhost,127.0.0.1,::1"
	return []string{
		"HTTP_PROXY=" + u, "HTTPS_PROXY=" + u, "http_proxy=" + u, "https_proxy=" + u,
		"NO_PROXY=" + local, "no_proxy=" + local,
		"NODE_USE_ENV_PROXY=1",
	}
}

// RunArgs are the docker run arguments of the proxy container. The allowlist
// is also a label, so Ensure sees when it changed.
func (p *Proxy) RunArgs() []string {
	return []string{"run", "--detach", "--name", p.container(),
		"--label", "lentera.sandbox=1",
		"--label", "lentera.allow=" + p.allow(),
		"--network", p.network(),
		"--memory", "64m", "--memory-swap", "64m",
		"--pids-limit", "64",
		"--cpus", "0.5",
		"--read-only",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		"--user", "65534:65534",
		"--entrypoint", "/usr/local/bin/lentera-proxy",
		p.image(), "-listen", ":" + proxyPort, "-allow", p.allow(), "-mock", MockHost,
	}
}

// Ensure makes the internal network and starts the proxy when it is not
// running or its allowlist changed.
func (p *Proxy) Ensure(ctx context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.allow() == "" {
		return errors.New("runner: the network sandbox has an empty allowlist")
	}
	if err := p.ensureNetwork(ctx); err != nil {
		return err
	}
	out, err := p.docker(ctx, "inspect", "--format", `{{.State.Running}} {{index .Config.Labels "lentera.allow"}}`, p.container())
	if err == nil && strings.TrimSpace(out) == "true "+p.allow() {
		return nil
	}
	_, _ = p.docker(ctx, "rm", "--force", p.container())
	if _, err := p.docker(ctx, p.RunArgs()...); err != nil {
		return fmt.Errorf("runner: start the proxy: %w", err)
	}
	if _, err := p.docker(ctx, "network", "connect", "bridge", p.container()); err != nil {
		return fmt.Errorf("runner: connect the proxy to the bridge network: %w", err)
	}
	// lentera-proxy writes "listen" after it opens its port.
	deadline := time.Now().Add(10 * time.Second)
	for {
		if out, err := p.docker(ctx, "logs", p.container()); err == nil && strings.Contains(out, "lentera-proxy: listen") {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("runner: the proxy did not get ready in 10s")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// ensureNetwork makes the internal network. It refuses a network of the
// same name that is not internal, because that network has a way out.
func (p *Proxy) ensureNetwork(ctx context.Context) error {
	out, err := p.docker(ctx, "network", "inspect", "--format", "{{.Internal}}", p.network())
	if err != nil {
		if _, err := p.docker(ctx, "network", "create", "--internal", "--label", "lentera.sandbox=1", p.network()); err != nil {
			return fmt.Errorf("runner: create the internal network: %w", err)
		}
		return nil
	}
	if strings.TrimSpace(out) != "true" {
		return fmt.Errorf("runner: the network %s is not internal: remove it, and the runner makes it again", p.network())
	}
	return nil
}

func (p *Proxy) docker(ctx context.Context, args ...string) (string, error) {
	d := &Docker{Binary: p.Binary}
	return d.cmd(ctx, nil, nil, args...)
}
