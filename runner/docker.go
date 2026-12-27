package runner

import (
	"archive/tar"
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Docker is the Sandbox on one always-on container. It calls the docker
// CLI with os/exec. Each run gets a fresh /work/<run-id> folder that is
// deleted after the run.
type Docker struct {
	Binary    string // default "docker"
	Image     string // default "lentera-runner:latest"
	Container string // default "lentera-sandbox"
	Memory    string // default "1024m"
	PIDs      int    // default 256
	TimeLimit time.Duration
	// OutputLimit is the number of output bytes that a run keeps.
	OutputLimit int
	// Proxy, when set, makes this the network sandbox (LEN-071): the
	// container is on the internal network of the proxy, and the proxy is
	// its only way out. Without Proxy, the container has no network.
	Proxy *Proxy

	mu sync.Mutex
}

func (d *Docker) binary() string    { return or(d.Binary, "docker") }
func (d *Docker) image() string     { return or(d.Image, "lentera-runner:latest") }
func (d *Docker) container() string { return or(d.Container, "lentera-sandbox") }

func (d *Docker) timeLimit() time.Duration {
	if d.TimeLimit > 0 {
		return d.TimeLimit
	}
	return TimeLimit
}

func (d *Docker) outputLimit() int {
	if d.OutputLimit > 0 {
		return d.OutputLimit
	}
	return OutputLimit
}

func or(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}

// RunArgs are the docker run arguments of the sandbox container.
func (d *Docker) RunArgs() []string {
	pids := d.PIDs
	if pids <= 0 {
		pids = 256
	}
	// The Go linker reads about 500 MB of cached packages for a Laravel
	// lesson. With 512m, a server with a slow disk reads them again and
	// again, and the run reaches the time limit (LEN-130).
	memory := or(d.Memory, "1024m")
	args := []string{"run", "--detach", "--name", d.container(),
		"--label", "lentera.sandbox=1"}
	if d.Proxy == nil {
		args = append(args, "--network", "none")
	} else {
		args = append(args, "--network", d.Proxy.network())
		for _, e := range d.Proxy.Env() {
			args = append(args, "--env", e)
		}
	}
	return append(args,
		"--memory", memory, "--memory-swap", memory,
		"--pids-limit", strconv.Itoa(pids),
		"--cpus", "1",
		"--read-only",
		"--tmpfs", "/tmp:rw,exec,nosuid,nodev,size=192m,mode=1777",
		"--tmpfs", "/work:rw,exec,nosuid,nodev,size=128m,mode=1777",
		"--cap-drop", "ALL",
		"--security-opt", "no-new-privileges",
		// The container process is not the run user, so the cleanup of a
		// run cannot stop the container.
		"--user", "65534:65534",
		"--init",
		d.image(),
	)
}

// Ensure starts the container when it does not exist or is not running.
func (d *Docker) Ensure(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.Proxy != nil {
		if err := d.Proxy.Ensure(ctx); err != nil {
			return err
		}
	}
	out, err := d.cmd(ctx, nil, nil, "inspect", "--format", "{{.State.Running}}", d.container())
	if err == nil && strings.TrimSpace(out) == "true" {
		return nil
	}
	return d.start(ctx)
}

// Restart removes the container and starts a new one.
func (d *Docker) Restart(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.start(ctx)
}

// Stop removes the container. Ensure starts it again when a run needs it.
func (d *Docker) Stop(ctx context.Context) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, err := d.cmd(ctx, nil, nil, "rm", "--force", d.container()); err != nil && !errors.Is(err, ErrDown) {
		return err
	}
	return nil
}

func (d *Docker) start(ctx context.Context) error {
	_, _ = d.cmd(ctx, nil, nil, "rm", "--force", d.container())
	if d.Proxy != nil {
		if err := d.Proxy.Ensure(ctx); err != nil {
			return err
		}
	}
	if _, err := d.cmd(ctx, nil, nil, d.RunArgs()...); err != nil {
		return fmt.Errorf("runner: start the sandbox: %w", err)
	}
	// sandbox-init copies the Go build cache, then makes /tmp/.ready.
	deadline := time.Now().Add(30 * time.Second)
	for {
		if _, err := d.cmd(ctx, nil, nil, "exec", d.container(), "test", "-f", "/tmp/.ready"); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("runner: the sandbox did not get ready in 30s")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// Run runs the job. When the container is down, Run restarts it and tries
// one more time.
func (d *Docker) Run(ctx context.Context, job Job) (Result, error) {
	if err := d.Ensure(ctx); err != nil {
		return Result{}, err
	}
	res, err := d.run(ctx, job)
	if errors.Is(err, ErrDown) {
		if err := d.Restart(ctx); err != nil {
			return Result{}, err
		}
		res, err = d.run(ctx, job)
	}
	return res, err
}

func (d *Docker) run(ctx context.Context, job Job) (Result, error) {
	for _, f := range job.Files {
		if err := ValidName(f.Name); err != nil {
			return Result{}, err
		}
	}
	id, err := runID()
	if err != nil {
		return Result{}, err
	}
	unlock, err := d.lock(ctx)
	if err != nil {
		return Result{}, err
	}
	defer unlock()
	dir := "/work/" + id
	archive, err := tarOf(job)
	if err != nil {
		return Result{}, err
	}
	if _, err := d.cmd(ctx, bytes.NewReader(archive), nil, "exec", "--interactive", "--user", "runner", d.container(),
		"sh", "-c", `mkdir -m 0700 "$0" && tar -x -C "$0"`, dir); err != nil {
		return Result{}, err
	}
	defer d.cleanup(dir)

	limit := d.timeLimit()
	output := &capWriter{limit: d.outputLimit()}
	start := time.Now()
	_, runErr := d.cmd(ctx, nil, output, "exec", "--user", "runner", "--workdir", dir, d.container(),
		"lentera-run", dir, strconv.Itoa(int(limit/time.Second))+"s")
	res := Result{Output: output.String(), Cut: output.cut, Duration: time.Since(start)}
	var exitErr *ExitError
	switch {
	case runErr == nil:
	case errors.As(runErr, &exitErr):
		res.ExitCode = exitErr.Code
	default:
		return res, runErr
	}
	// When the timeout kills its process group, the exit status is the
	// signal number (9) or 128+9.
	if (res.ExitCode == 137 || res.ExitCode == 9) && res.Duration >= limit-250*time.Millisecond {
		res.TimedOut = true
		res.ExitCode = 137
	}

	if job.Capture {
		stdout := &capWriter{limit: d.outputLimit()}
		if _, err := d.cmd(ctx, nil, stdout, "exec", "--user", "runner", d.container(),
			"sh", "-c", `cat "$0/.lentera/stdout" 2>/dev/null || true`, dir); err != nil {
			return res, err
		}
		res.Stdout = stdout.String()
		res.Cut = res.Cut || stdout.cut
	}
	return res, nil
}

// runLock is the lock file of the runs in the container. The container
// user (nobody) holds it, so the cleanup of a run (kill -1 and the delete
// of the runner files) cannot touch it.
const runLock = "/tmp/.lentera-run.lock"

// lock waits for the run lock of the container and holds it until unlock.
// The cleanup of a run ends every process and file of the runner user, so
// two runs at the same time would end each other (LEN-080). The worker
// runs one job at a time, but content:verify and the practice commands
// are other processes on the same container. The lock lives in the
// container, because the services have a private /tmp each. A holder that
// dies closes its stdin, and cat ends, so the lock goes free.
func (d *Docker) lock(ctx context.Context) (func(), error) {
	c := exec.Command(d.binary(), "exec", "--interactive", d.container(),
		"flock", runLock, "sh", "-c", "echo locked; exec cat >/dev/null")
	stdin, err := c.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := c.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	c.Stderr = &stderr
	if err := c.Start(); err != nil {
		return nil, err
	}
	release := func() {
		_ = stdin.Close()
		_ = c.Wait()
	}
	got := make(chan error, 1)
	go func() {
		line, err := bufio.NewReader(stdout).ReadString('\n')
		if err == nil && line != "locked\n" {
			err = fmt.Errorf("unexpected output %q", line)
		}
		got <- err
	}()
	select {
	case err := <-got:
		if err != nil {
			release()
			msg := strings.TrimSpace(stderr.String())
			if strings.Contains(msg, "is not running") || strings.Contains(msg, "No such container") {
				return nil, fmt.Errorf("%w: %s", ErrDown, msg)
			}
			return nil, fmt.Errorf("runner: run lock: %w: %s", err, msg)
		}
		return release, nil
	case <-ctx.Done():
		_ = c.Process.Kill()
		release()
		return nil, ctx.Err()
	}
}

// cleanup kills every process of the run session and deletes the folder.
// It runs with its own context, so a canceled run is still cleaned up.
func (d *Docker) cleanup(dir string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// kill -1 reaches every process of the runner user except this shell,
	// also a process that left the session with setsid. The container's own
	// process is another user, so it stays. Then delete every runner file
	// in /tmp and /work, so nothing goes to the next run.
	script := `kill -KILL -1 2>/dev/null || true
find /tmp /work -mindepth 1 -user runner -type d -exec chmod u+rwx {} + 2>/dev/null || true
find /tmp /work -mindepth 1 -user runner -delete 2>/dev/null || true
rm -rf "$0"`
	_, _ = d.cmd(ctx, nil, nil, "exec", "--user", "runner", d.container(), "sh", "-c", script, dir)
}

// ExitError is a non-zero exit of the command in the container.
type ExitError struct {
	Code   int
	Stderr string
}

func (e *ExitError) Error() string {
	return fmt.Sprintf("runner: exit status %d: %s", e.Code, strings.TrimSpace(e.Stderr))
}

// cmd runs the docker CLI. When stdout is nil, cmd returns the output.
func (d *Docker) cmd(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) (string, error) {
	c := exec.CommandContext(ctx, d.binary(), args...)
	var out bytes.Buffer
	// Learner code can write to the stderr of the processes above run.sh,
	// so stderr has the same cap as the output.
	stderr := &capWriter{limit: d.outputLimit()}
	c.Stdin = stdin
	c.Stdout = &out
	if stdout != nil {
		c.Stdout = stdout
	}
	c.Stderr = stderr
	err := c.Run()
	if err == nil {
		return out.String(), nil
	}
	if ctx.Err() != nil {
		return out.String(), ctx.Err()
	}
	msg := stderr.String()
	if strings.Contains(msg, "is not running") || strings.Contains(msg, "No such container") {
		return out.String(), fmt.Errorf("%w: %s", ErrDown, strings.TrimSpace(msg))
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		// The docker CLI gives 125 and 126 for its own errors.
		// Docker uses 125 to 127 for its own errors, but learner code can
		// exit with these codes too. Only the Docker message tells them apart.
		if !dockerFailed(exitErr.ExitCode(), msg) {
			return out.String(), &ExitError{Code: exitErr.ExitCode(), Stderr: msg}
		}
	}
	return out.String(), fmt.Errorf("runner: docker %s: %v: %s", args[0], err, strings.TrimSpace(msg))
}

func dockerFailed(code int, stderr string) bool {
	if code < 125 || code > 127 {
		return false
	}
	for _, s := range []string{"Error response from daemon", "OCI runtime", "docker:", "Cannot connect to the Docker daemon"} {
		if strings.Contains(stderr, s) {
			return true
		}
	}
	return false
}

func runID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func tarOf(job Job) ([]byte, error) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	dirs := map[string]bool{}
	add := func(name, content string, mode int64) error {
		for i := strings.Index(name, "/"); i >= 0; i = nextSlash(name, i) {
			dir := name[:i]
			if !dirs[dir] {
				dirs[dir] = true
				if err := tw.WriteHeader(&tar.Header{Name: dir + "/", Typeflag: tar.TypeDir, Mode: 0o755}); err != nil {
					return err
				}
			}
		}
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(content))}); err != nil {
			return err
		}
		_, err := io.WriteString(tw, content)
		return err
	}
	if err := add(".lentera/run.sh", job.Script, 0o644); err != nil {
		return nil, err
	}
	for _, f := range job.Files {
		if err := add(f.Name, f.Content, 0o644); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func nextSlash(s string, i int) int {
	j := strings.Index(s[i+1:], "/")
	if j < 0 {
		return -1
	}
	return i + 1 + j
}

// capWriter keeps the first and the last half of limit bytes. A learner who
// prints in a loop still sees the error at the end of the output.
type capWriter struct {
	limit int
	head  bytes.Buffer
	tail  []byte
	cut   bool
}

// cutMark goes between the head and the tail of a cut output.
const cutMark = "\n\n[... the output is cut: it was too long ...]\n\n"

func (w *capWriter) Write(p []byte) (int, error) {
	n := len(p)
	if room := w.limit/2 - w.head.Len(); room > 0 {
		take := min(room, len(p))
		w.head.Write(p[:take])
		p = p[take:]
	}
	if len(p) == 0 {
		return n, nil
	}
	keep := w.limit - w.limit/2
	w.tail = append(w.tail, p...)
	if len(w.tail) > keep {
		w.cut = true
		w.tail = append(w.tail[:0], w.tail[len(w.tail)-keep:]...)
	}
	return n, nil
}

func (w *capWriter) String() string {
	out := w.head.String()
	if w.cut {
		out += cutMark
	}
	return strings.ToValidUTF8(out+string(w.tail), "�")
}
