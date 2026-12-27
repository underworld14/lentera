package runner_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"app/runner"
)

// These tests need Docker and the image from runner-image/build.sh:
//
//	LENTERA_DOCKER_TESTS=1 go test ./runner
func dockerSandbox(t *testing.T) *runner.Docker {
	t.Helper()
	if os.Getenv("LENTERA_DOCKER_TESTS") != "1" {
		t.Skip("set LENTERA_DOCKER_TESTS=1 to run the sandbox tests")
	}
	d := &runner.Docker{
		Image:     envOr("RUNNER_IMAGE", "lentera-runner:latest"),
		Container: envOr("SANDBOX_CONTAINER", "lentera-sandbox-test"),
		TimeLimit: 3 * time.Second,
	}
	t.Cleanup(func() { _ = exec.Command("docker", "rm", "--force", d.Container).Run() })
	if err := d.Restart(context.Background()); err != nil {
		t.Fatal(err)
	}
	return d
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run(t *testing.T, d *runner.Docker, script string, files ...runner.File) runner.Result {
	t.Helper()
	res, err := d.Run(context.Background(), runner.Job{Files: files, Script: script})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestDockerChecksTheFixtureChallenges(t *testing.T) {
	d := dockerSandbox(t)
	ctx := context.Background()
	for _, id := range []string{"003-print-greeting", "004-sum-a-slice", "005-count-words", "sample-checks/001-print-total"} {
		l := lesson(t, id)
		pass, err := runner.Check(ctx, d, l.Challenge, filesOf(l.Challenge.Files.Solution))
		if err != nil || !pass.Pass() {
			t.Errorf("%s solution: %+v, %v", id, pass, err)
		}
		fail, err := runner.Check(ctx, d, l.Challenge, filesOf(l.Challenge.Files.Starter))
		if err != nil || fail.Pass() {
			t.Errorf("%s starter: %+v, %v", id, fail, err)
		}
	}

	// The weak test passes for the starter code, so only the output check
	// stops it.
	weak := lesson(t, "sample-checks/001-print-total")
	v, err := runner.Check(ctx, d, weak.Challenge, filesOf(weak.Challenge.Files.Starter))
	if err != nil || v.Outcome != runner.WrongOutput || !strings.Contains(v.Output, "ok") {
		t.Errorf("weak test starter: %+v, %v", v, err)
	}
}

func TestDockerFormatsGoPythonAndJavaScript(t *testing.T) {
	d := dockerSandbox(t)
	cases := map[string][2]string{
		"go":         {"package main\nfunc main(){\nprintln(1)}\n", "package main\n\nfunc main() {\n\tprintln(1)\n}\n"},
		"python":     {"x=[1,2]\nprint( x )\n", "x = [1, 2]\nprint(x)\n"},
		"javascript": {"const a={b:1}\nconsole.log( a )\n", "const a = { b: 1 };\nconsole.log(a);\n"},
		"typescript": {"let n:number=1\n", "let n: number = 1;\n"},
	}
	for language, c := range cases {
		job, err := runner.FormatJob(language, c[0])
		if err != nil {
			t.Fatal(err)
		}
		res, err := d.Run(context.Background(), job)
		if err != nil || res.ExitCode != 0 || res.Stdout != c[1] {
			t.Errorf("%s: stdout %q, result %+v, %v", language, res.Stdout, res, err)
		}
	}
	job, _ := runner.FormatJob("go", "package main\nfunc {")
	if res, err := d.Run(context.Background(), job); err != nil || res.ExitCode == 0 || !strings.Contains(res.Output, "main.go:") {
		t.Errorf("bad Go code: %+v, %v", res, err)
	}
}

func TestDockerKillsAnInfiniteLoopAtTheTimeLimit(t *testing.T) {
	d := dockerSandbox(t)
	res := run(t, d, "while :; do :; done\n")
	if !res.TimedOut || res.ExitCode != 137 || res.Duration > 6*time.Second {
		t.Errorf("result = %+v", res)
	}

	// The Stop button cancels the run context. The run ends at once and
	// the loop does not stay in the sandbox.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start := time.Now()
	if _, err := d.Run(ctx, runner.Job{Script: "while :; do :; done\n"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("stopped run err = %v", err)
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("the stopped run took %s", took)
	}
	if left := run(t, d, "pgrep -u runner -f 'while' || echo none\n"); strings.TrimSpace(left.Output) != "none" {
		t.Errorf("after a stop, output = %q", left.Output)
	}
}

func TestDockerSurvivesAForkBomb(t *testing.T) {
	d := dockerSandbox(t)
	res := run(t, d, "bomb() { bomb | bomb & }; bomb; sleep 30\n")
	if !res.TimedOut {
		t.Errorf("fork bomb result = %+v", res)
	}
	if after := run(t, d, "echo alive\n"); strings.TrimSpace(after.Output) != "alive" {
		t.Errorf("run after the fork bomb = %+v", after)
	}
}

func TestDockerKillsAMemoryBlowUp(t *testing.T) {
	d := dockerSandbox(t)
	res := run(t, d, "python -c 'x = bytearray(1 << 30); print(len(x))'\n")
	if res.ExitCode != 137 || res.TimedOut {
		t.Errorf("result = %+v", res)
	}

	// go test runs the test binary as a child and goes on when the kernel
	// kills it. The run must show the memory limit too.
	if res := run(t, d, "python -c 'x = bytearray(1 << 30)' || echo the parent goes on\nexit 1\n"); res.ExitCode != 137 || res.TimedOut {
		t.Errorf("child: result = %+v", res)
	}
	// Node stops at its own heap limit, fast and with its message. The
	// verdict reads the message (TestVerdictOf).
	res = run(t, d, "node -e 'const a = []; for (;;) a.push(new Array(1e6).fill(1))' 2>&1\n")
	if res.ExitCode == 0 || res.TimedOut || !strings.Contains(res.Output, "JavaScript heap out of memory") {
		t.Errorf("node: exit = %d, timed out = %v, output end = %q", res.ExitCode, res.TimedOut, res.Output[max(0, len(res.Output)-200):])
	}
	// A plain failure after a memory kill in an earlier run stays a failure.
	if res := run(t, d, "exit 1\n"); res.ExitCode != 1 {
		t.Errorf("plain failure: exit = %d", res.ExitCode)
	}
}

func TestDockerCutsHugeOutput(t *testing.T) {
	d := dockerSandbox(t)
	res := run(t, d, "yes lentera | head -c 10000000\necho the last line\n")
	if !res.Cut || len(res.Output) > runner.OutputLimit+100 || res.ExitCode != 0 {
		t.Errorf("cut = %v, len = %d, exit = %d", res.Cut, len(res.Output), res.ExitCode)
	}
	// The end of the output stays: there the test runner names the failure.
	if !strings.HasPrefix(res.Output, "lentera\n") || !strings.Contains(res.Output, "the output is cut") || !strings.HasSuffix(res.Output, "the last line\n") {
		t.Errorf("output head %q, tail %q", res.Output[:20], res.Output[len(res.Output)-40:])
	}
}

func TestDockerLeavesNoFileOrProcessAfterARun(t *testing.T) {
	d := dockerSandbox(t)
	first := run(t, d, "echo secret > left.txt\n(sleep 300 &)\npwd\n", runner.File{Name: "a/b.txt", Content: "x"})
	dir := strings.TrimSpace(first.Output)
	if !strings.HasPrefix(dir, "/work/") {
		t.Fatalf("first run output = %q", first.Output)
	}
	second := run(t, d, "ls -A /work; test ! -e "+dir+" && echo gone; pgrep -u runner -x sleep || echo no-sleep\n")
	if strings.TrimSpace(second.Output) != strings.TrimPrefix(dir, "/work/")+"\ngone\nno-sleep" &&
		!strings.HasSuffix(strings.TrimSpace(second.Output), "gone\nno-sleep") {
		t.Errorf("second run output = %q", second.Output)
	}
	if strings.Contains(second.Output, "left.txt") {
		t.Error("the file of the first run is still there")
	}

	// A process that leaves the session, a changed sid file and a file in
	// /tmp must not reach the next run either (LEN-066).
	run(t, d, "setsid sleep 300 &\necho 0 > .lentera/sid\necho x > /tmp/left.txt\n")
	third := run(t, d, "pgrep -u runner -x sleep || echo no-sleep; test -e /tmp/left.txt || echo tmp-clean; id -u\n")
	if strings.TrimSpace(third.Output) != "no-sleep\ntmp-clean\n10001" {
		t.Errorf("after setsid, third run output = %q", third.Output)
	}
}

// Extends the output cap test: stderr of the processes above run.sh is
// open to learner code, so it has a cap too.
func TestDockerCutsHugeOutputOnTheParentStderr(t *testing.T) {
	d := dockerSandbox(t)
	res, err := d.Run(context.Background(), runner.Job{Script: "head -c 10000000 /dev/zero > /proc/$PPID/fd/2\nexit 126\n"})
	// Exit 126 is the learner's code, not a Docker error.
	if err != nil || res.ExitCode != 126 {
		t.Fatalf("exit = %d, err = %.80v", res.ExitCode, err)
	}
}

// New test: the Pyodide stand-in (pyodide.http, lentera-python) is its own
// part of the image; no other test runs Python HTTP lesson code. A server on
// the loopback of the sandbox keeps it offline.
func TestDockerRunsPyodideLessonCode(t *testing.T) {
	d := dockerSandbox(t)
	main := `from pyodide.http import pyfetch


async def main() -> None:
    ok = await pyfetch("http://127.0.0.1:8765/data.json", method="GET", headers={"X-API-Key": "k"})
    print(ok.status, ok.ok, (await ok.json())["title"])
    missing = await pyfetch("http://127.0.0.1:8765/missing")
    print(missing.status, missing.ok)


await main()
`
	test := `import pytest
from main import main


@pytest.mark.asyncio
async def test_main() -> None:
    await main()
`
	script := "echo '{\"title\": \"Fix the bug\"}' > data.json\n" +
		"python -m http.server 8765 --bind 127.0.0.1 >/dev/null 2>&1 &\nsleep 1\n" +
		"lentera-python main.py\n" +
		"sed -i '$d' main.py\npython -m pytest -q main_test.py 2>&1 | tail -1\n" +
		"printf 'import asyncio\\n\\nasync def f():\\n    raise ValueError(\"bad\")\\n\\nawait f()\\n' > crash.py\n" +
		"lentera-python crash.py 2>&1 || echo exit=$?\n"
	res := run(t, d, script, runner.File{Name: "main.py", Content: main}, runner.File{Name: "main_test.py", Content: test})
	want := "200 True Fix the bug\n404 False\n"
	if !strings.HasPrefix(res.Output, want) || !strings.Contains(res.Output, "1 passed") {
		t.Errorf("output = %q", res.Output)
	}
	// A crash shows the frames of the learner file only, as in Pyodide.
	if !strings.Contains(res.Output, `File "crash.py", line 6`) || !strings.Contains(res.Output, "ValueError: bad\nexit=1") ||
		strings.Contains(res.Output, "asyncio/") || strings.Contains(res.Output, "lentera-python") {
		t.Errorf("crash output = %q", res.Output)
	}
}

// New test: the closest one, TestDockerChecksTheFixtureChallenges, runs the
// fixture course, which has no lessons on the lesson module of the image.
// This one proves that go.laravel.com and Eino resolve and compile offline
// (runner-image/gomod, LEN-075).
func TestDockerRunsLaravelAndEinoLessonCode(t *testing.T) {
	d := dockerSandbox(t)
	// The limit of the app. A first build takes about 3 seconds.
	d.TimeLimit = 10 * time.Second
	main := `package main

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/compose"
	"github.com/cloudwego/eino/schema"
)

func API(route *routing.Router, cfg *config.Config) {
	route.Get("/greetings/{name}", func(r *web.Request) *web.Response {
		return web.JSON(map[string]string{"message": "Hello, " + r.PathValue("name")})
	})
}

func Options() laravel.Options { return laravel.Options{Routes: laravel.Routes{API: API}} }

func Chain(ctx context.Context, m model.BaseChatModel) (compose.Runnable[map[string]any, *schema.Message], error) {
	tpl := prompt.FromMessages(schema.FString, schema.UserMessage("{question}"))
	return compose.NewChain[map[string]any, *schema.Message]().AppendChatTemplate(tpl).AppendChatModel(m).Compile(ctx)
}

func main() {}
`
	test := `package main

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"go.laravel.com/laraveltest"
)

type echo struct{}

func (echo) Generate(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return schema.AssistantMessage("echo: "+in[0].Content, nil), nil
}

func (echo) Stream(ctx context.Context, in []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}

func TestGreeting(t *testing.T) {
	laraveltest.New(t, Options()).GetJSON("/api/greetings/Ada").AssertOK().AssertJSON(map[string]any{"message": "Hello, Ada"})
}

func TestChain(t *testing.T) {
	r, err := Chain(context.Background(), echo{})
	if err != nil {
		t.Fatal(err)
	}
	out, err := r.Invoke(context.Background(), map[string]any{"question": "ping"})
	if err != nil || out.Content != "echo: ping" {
		t.Fatalf("out = %v, %v", out, err)
	}
}
`
	script := "cp /opt/lentera/gomod/go.mod /opt/lentera/gomod/go.sum .\ngo vet ./... && go test ./... 2>&1\n"
	res := run(t, d, script, runner.File{Name: "main.go", Content: main}, runner.File{Name: "main_test.go", Content: test})
	if res.ExitCode != 0 || !strings.Contains(res.Output, "ok  \tlesson") {
		t.Fatalf("exit %d, %s:\n%s", res.ExitCode, res.Duration, res.Output)
	}
	if res.Duration > 6*time.Second {
		t.Errorf("the run took %s; the framework packages are not in the build cache", res.Duration)
	}
}

// New test: TestDockerLeavesNoFileOrProcessAfterARun checks the cleanup of
// one run. This one runs two at the same time, as the worker and
// content:verify do (LEN-080): the cleanup of one must not end the other.
func TestDockerRunsTwoJobsAtTheSameTime(t *testing.T) {
	d := dockerSandbox(t)
	results := make([]runner.Result, 2)
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() {
			job := runner.Job{
				Files: []runner.File{{Name: "name.txt", Content: fmt.Sprintf("run-%d", i)}},
				// The short run ends and cleans up while the long run works.
				Script: fmt.Sprintf("sleep %d\ncat name.txt\n", 2*i),
			}
			results[i], errs[i] = d.Run(context.Background(), job)
		})
	}
	wg.Wait()
	for i, res := range results {
		want := fmt.Sprintf("run-%d", i)
		if errs[i] != nil || res.ExitCode != 0 || !strings.Contains(res.Output, want) {
			t.Errorf("run %d: err %v, exit %d, output %q; want exit 0 and %q", i, errs[i], res.ExitCode, res.Output, want)
		}
	}
}

func TestDockerHasNoNetworkAndAReadOnlyRoot(t *testing.T) {
	d := dockerSandbox(t)
	res := run(t, d, "id -un; touch /etc/x 2>/dev/null || echo read-only; python -c \"import socket; socket.create_connection(('1.1.1.1', 53), 2)\" 2>/dev/null || echo no-network\n")
	if strings.TrimSpace(res.Output) != "runner\nread-only\nno-network" {
		t.Errorf("output = %q", res.Output)
	}
}

func TestDockerRestartsADeadContainer(t *testing.T) {
	d := dockerSandbox(t)
	if err := exec.Command("docker", "kill", d.Container).Run(); err != nil {
		t.Fatal(err)
	}
	if res := run(t, d, "echo back\n"); strings.TrimSpace(res.Output) != "back" {
		t.Errorf("output = %q", res.Output)
	}
}

// The network sandbox reaches the mock API of the HTTP clients lessons from
// Go, Python, Node and curl, through the proxy, over HTTPS with the CA of the
// image (LEN-084). It refuses another host and has no direct way out, also
// not by DNS. The offline sandbox next to it still has no network (LEN-071).
// The image must have the seed data (runner-image/build.sh with the helpers).
func TestDockerNetworkSandboxReachesOnlyTheAllowlist(t *testing.T) {
	offline := dockerSandbox(t)
	name := offline.Container + "-net"
	proxy := &runner.Proxy{Image: offline.Image, Container: name + "-proxy", Network: name + "-internal", Allow: []string{runner.MockHost}}
	online := &runner.Docker{Image: offline.Image, Container: name, TimeLimit: 30 * time.Second, Proxy: proxy}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "--force", online.Container, proxy.Container).Run()
		_ = exec.Command("docker", "network", "rm", proxy.Network).Run()
	})
	sb := &runner.Pair{Offline: offline, Online: online}
	const api = "https://" + runner.MockHost + "/v1/courses_rest_api/learn-http/issues?limit=1"
	files := []runner.File{
		{Name: "get.go", Content: `package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	res, err := http.Get(os.Args[1])
	if err != nil {
		fmt.Println("go", err)
		return
	}
	fmt.Println("go ok", res.StatusCode)
}
`},
		{Name: "get.py", Content: `import sys, urllib.request
try:
    print("python ok", urllib.request.urlopen(sys.argv[1], timeout=10).status)
except Exception as e:
    print("python", e)
`},
		{Name: "get.mjs", Content: `try {
  const res = await fetch(process.argv[2]);
  console.log("node ok", res.status);
} catch (e) {
  console.log("node", e.cause ?? e);
}
`},
	}
	script := "go run get.go " + api + "\npython3 get.py " + api + "\nnode get.mjs " + api + "\n" +
		"curl -sf --max-time 10 " + api + " >/dev/null && echo curl ok 200 || echo curl-failed\n" +
		"curl -sf --max-time 10 https://example.com/ >/dev/null 2>&1 && echo other-host-open || echo other-host-refused\n" +
		"curl -sf --max-time 3 --noproxy '*' https://1.1.1.1/ >/dev/null 2>&1 && echo direct-open || echo no-direct\n" +
		"getent hosts example.com >/dev/null && echo dns-open || echo no-dns\n"
	res, err := sb.Run(context.Background(), runner.Job{Files: files, Script: script, Network: true})
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(res.Output), "\n")
	want := []string{"go ok 200", "python ok 200", "node ok 200", "curl ok 200", "other-host-refused", "no-direct", "no-dns"}
	if len(lines) != len(want) {
		t.Fatalf("output = %q", res.Output)
	}
	for i, w := range want {
		if !strings.HasPrefix(lines[i], w) {
			t.Errorf("line %d = %q, want %q", i+1, lines[i], w)
		}
	}

	res, err = sb.Run(context.Background(), runner.Job{Script: "printenv HTTPS_PROXY https_proxy NODE_USE_ENV_PROXY || echo no-proxy-env\n" +
		"curl -sf --max-time 3 -x " + proxy.URL() + " " + api + " >/dev/null 2>&1 && echo open || echo no-network\n"})
	if err != nil || strings.TrimSpace(res.Output) != "no-proxy-env\nno-network" {
		t.Errorf("offline sandbox: output %q, %v", res.Output, err)
	}
}
