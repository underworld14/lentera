// Package runner runs learner code in the sandbox container. Handlers and
// jobs use the small Sandbox interface, so tests can use Fake.
package runner

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"sync"
	"time"
)

// Defaults from docs/architecture.md.
const (
	TimeLimit   = 10 * time.Second
	OutputLimit = 64 << 10
)

// File is one file of a run. Name is a relative path in the work folder.
type File struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// Job is one run in a fresh work folder. The sandbox writes Files, then
// runs Script with sh. Stdout of the Capture step goes to Result.Stdout.
type Job struct {
	Files  []File
	Script string
	// Capture tells that the script writes .lentera/stdout, which the
	// sandbox returns in Result.Stdout.
	Capture bool
	// Network tells that the job must run in the network sandbox.
	Network bool
}

// Result is what a run gave.
type Result struct {
	// Output is stdout and stderr together, cut at OutputLimit.
	Output   string
	Stdout   string
	Cut      bool
	ExitCode int
	TimedOut bool
	Duration time.Duration
}

// Killed tells that the kernel or the timeout killed the run (SIGKILL).
func (r Result) Killed() bool { return r.ExitCode == 137 }

// Sandbox runs jobs.
type Sandbox interface {
	Run(ctx context.Context, job Job) (Result, error)
}

// Pair runs a job that needs the network in Online, the network sandbox
// behind the allowlist proxy, and every other job in Offline, which has no
// network (LEN-071).
type Pair struct {
	Offline Sandbox
	Online  Sandbox
}

// ErrNoNetwork tells that a job needs the network but there is no network
// sandbox.
var ErrNoNetwork = errors.New("runner: the job needs the network sandbox, but there is none")

// Run runs the job in the sandbox that the job needs.
func (p *Pair) Run(ctx context.Context, job Job) (Result, error) {
	if !job.Network {
		return p.Offline.Run(ctx, job)
	}
	if p.Online == nil {
		return Result{}, ErrNoNetwork
	}
	return p.Online.Run(ctx, job)
}

// Restart starts a new offline sandbox and stops the network sandbox. The
// next job that needs the network starts it again, so it uses no memory
// while no one does a network lesson.
func (p *Pair) Restart(ctx context.Context) error {
	if r, ok := p.Offline.(interface{ Restart(context.Context) error }); ok {
		if err := r.Restart(ctx); err != nil {
			return err
		}
	}
	if s, ok := p.Online.(interface{ Stop(context.Context) error }); ok {
		return s.Stop(ctx)
	}
	return nil
}

// ErrDown tells that the sandbox container is not running.
var ErrDown = errors.New("runner: the sandbox container is not running")

// ValidName checks a file name of a run. It must be a clean relative path.
func ValidName(name string) error {
	if name == "" || path.IsAbs(name) || strings.Contains(name, "\\") || path.Clean(name) != name ||
		name == "." || strings.HasPrefix(name, "../") || name == ".." || strings.HasPrefix(name, ".lentera") {
		return fmt.Errorf("runner: bad file name %q", name)
	}
	return nil
}

// Fake is a Sandbox for tests. It returns Result and Err, or calls Func
// when it is set.
type Fake struct {
	Result Result
	Err    error
	Func   func(Job) (Result, error)
	// Restarts counts the calls of Restart.
	Restarts int

	mu   sync.Mutex
	jobs []Job
}

// Run records the job and returns the canned result.
func (f *Fake) Run(ctx context.Context, job Job) (Result, error) {
	f.mu.Lock()
	f.jobs = append(f.jobs, job)
	f.mu.Unlock()
	if f.Func != nil {
		return f.Func(job)
	}
	return f.Result, f.Err
}

// Restart counts the restarts.
func (f *Fake) Restart(context.Context) error {
	f.mu.Lock()
	f.Restarts++
	f.mu.Unlock()
	return nil
}

// Jobs returns the jobs that Run got.
func (f *Fake) Jobs() []Job {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Job(nil), f.jobs...)
}
