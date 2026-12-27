package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"lentera/checkspec"
)

const token = "lnt_TESTTOKEN"

// app is a small copy of the CLI API of the app. It keeps the posted
// results.
type app struct {
	lesson  checkspec.Lesson
	results []checkspec.Result
}

func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Authorization") != "Bearer "+token {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	lessonPath := "/api/cli/courses/sample-go-basics/lessons/" + a.lesson.LessonID
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/cli/user":
		json.NewEncoder(w).Encode(map[string]string{"name": "Ada"})
	case r.Method == http.MethodGet && r.URL.Path == lessonPath+"/checks":
		json.NewEncoder(w).Encode(a.lesson)
	case r.Method == http.MethodPost && r.URL.Path == lessonPath+"/results":
		var result checkspec.Result
		if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		a.results = append(a.results, result)
		passed := true
		for _, s := range result.Steps {
			passed = passed && s.Passed
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"passed": passed, "completed": passed && len(a.results) == 1, "xp": map[bool]int{true: 10}[passed && len(a.results) == 1]})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// fakeRunner answers each command with a fixed output.
type fakeRunner struct {
	outputs  map[string]Output
	commands []string
	dirs     []string
}

func (f *fakeRunner) Run(_ context.Context, dir, command string) (Output, error) {
	f.commands = append(f.commands, command)
	f.dirs = append(f.dirs, dir)
	out, ok := f.outputs[command]
	if !ok {
		return Output{Stderr: "sh: not found", ExitCode: 127}, nil
	}
	return out, nil
}

func ptr[T any](v T) *T { return &v }

func helloLesson() checkspec.Lesson {
	return checkspec.Lesson{
		LessonID: "006-local-project", Title: "Local project",
		Steps: []checkspec.Step{{
			Kind: checkspec.KindCLI, Title: "Say hello", Command: "go run . hello",
			Expect: checkspec.Expect{ExitCode: ptr(0), StdoutContainsAll: []string{"hello"}},
		}},
	}
}

func setup(t *testing.T, lesson checkspec.Lesson) (*app, *httptest.Server, string) {
	t.Helper()
	a := &app{lesson: lesson}
	server := httptest.NewServer(a)
	t.Cleanup(server.Close)
	config := filepath.Join(t.TempDir(), "lentera", "config.json")
	t.Setenv("LENTERA_CONFIG", config)
	return a, server, config
}

func run(t *testing.T, runner Runner, stdin string, args ...string) (string, error) {
	t.Helper()
	cmd := newCommand(runner)
	var out bytes.Buffer
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String(), err
}

func login(t *testing.T, server *httptest.Server) {
	t.Helper()
	if _, err := run(t, &fakeRunner{}, token+"\n", "login", "--url", server.URL+"/"); err != nil {
		t.Fatalf("login: %v", err)
	}
}

func TestLoginSavesTheTokenOnlyForTheOwner(t *testing.T) {
	_, server, config := setup(t, helloLesson())

	out, err := run(t, &fakeRunner{}, "lnt_wrong\n", "login", "--url", server.URL)
	if err == nil || !strings.Contains(err.Error(), "does not accept the token") {
		t.Fatalf("login with a wrong token: err = %v", err)
	}
	if _, err := os.Stat(config); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a wrong token made the config: %v", err)
	}

	out, err = run(t, &fakeRunner{}, "  "+token+"\n", "login", "--url", server.URL+"/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "Signed in as Ada at "+server.URL+".") {
		t.Errorf("output = %q", out)
	}
	if strings.Contains(out, token) {
		t.Errorf("login printed the token: %q", out)
	}
	info, err := os.Stat(config)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("config mode = %v, want 0600", info.Mode().Perm())
	}
	cfg, err := loadConfig()
	if err != nil || cfg != (Config{URL: server.URL, Token: token}) {
		t.Errorf("config = %+v, %v", cfg, err)
	}

	out, err = run(t, &fakeRunner{}, "", "status")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"App:    " + server.URL, "Config: " + config, "User:   Ada"} {
		if !strings.Contains(out, want) {
			t.Errorf("status output %q has no %q", out, want)
		}
	}
	if strings.Contains(out, token) {
		t.Errorf("status printed the token: %q", out)
	}
}

func TestStatusAndCheckNeedALogin(t *testing.T) {
	setup(t, helloLesson())
	for _, args := range [][]string{{"status"}, {"check", "sample-go-basics/006-local-project"}} {
		if _, err := run(t, &fakeRunner{}, "", args...); !errors.Is(err, errNoLogin) {
			t.Errorf("%v: err = %v, want errNoLogin", args, err)
		}
	}
	// --version works without a login: the install guide runs it first.
	if out, err := run(t, &fakeRunner{}, "", "--version"); err != nil || !strings.Contains(out, "lentera version "+Version) {
		t.Errorf("--version = %q, %v", out, err)
	}
}

func TestCheckRunsTheStepsAndPostsTheResult(t *testing.T) {
	a, server, _ := setup(t, helloLesson())
	login(t, server)
	dir := t.TempDir()

	broken := &fakeRunner{outputs: map[string]Output{"go run . hello": {Stdout: "bye\n", ExitCode: 1}}}
	out, err := run(t, broken, "", "check", "sample-go-basics/006-local-project", "--dir", dir)
	if !errors.Is(err, ErrFailed) {
		t.Fatalf("err = %v, want ErrFailed", err)
	}
	if broken.dirs[0] != dir {
		t.Errorf("dir = %q, want %q", broken.dirs[0], dir)
	}
	for _, want := range []string{"Local project (sample-go-basics/006-local-project)", "FAIL  Say hello", `Expected the output to contain "hello".`, "Expected exit code 0, got 1.", "Failed: 1 of 1 steps failed."} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q has no %q", out, want)
		}
	}
	step := a.results[0].Steps[0]
	if step.Title != "Say hello" || step.Passed || !strings.Contains(step.Output, "$ go run . hello\nbye") {
		t.Errorf("posted step = %+v", step)
	}

	fixed := &fakeRunner{outputs: map[string]Output{"go run . hello": {Stdout: "hello, world\n"}}}
	out, err = run(t, fixed, "", "check", "sample-go-basics/006-local-project")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "PASS  Say hello") || !strings.Contains(out, "Passed. You completed this lesson before.") {
		t.Errorf("output = %q", out)
	}
	if len(a.results) != 2 || !a.results[1].Steps[0].Passed {
		t.Errorf("results = %+v", a.results)
	}

	if _, err := run(t, fixed, "", "check", "006-local-project"); err == nil || !strings.Contains(err.Error(), "<course>/<lesson>") {
		t.Errorf("check without a course: err = %v", err)
	}
	if _, err := run(t, fixed, "", "check", "sample-go-basics/missing"); err == nil || !strings.Contains(err.Error(), "no project lesson") {
		t.Errorf("check of a missing lesson: err = %v", err)
	}
}

func TestCheckSendsRequestsToTheBaseURL(t *testing.T) {
	project := http.NewServeMux()
	project.HandleFunc("GET /api/users", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("[]")) })
	project.HandleFunc("POST /api/users", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(body)
	})
	projectServer := httptest.NewServer(project)
	defer projectServer.Close()

	lesson := checkspec.Lesson{LessonID: "012-users-api", Title: "Users API", Steps: []checkspec.Step{
		{Kind: checkspec.KindHTTP, Title: "List users", Method: "GET", URL: "/api/users", Expect: checkspec.Expect{Status: ptr(200), BodyContains: []string{"[]"}}},
		{Kind: checkspec.KindHTTP, Title: "Make a user", Method: "POST", URL: "/api/users", BodyFormat: "json", Body: `{"name":"Ada"}`, Expect: checkspec.Expect{Status: ptr(201), BodyContains: []string{`"name":"Ada"`}}},
		{Kind: checkspec.KindHTTP, Method: "GET", URL: projectServer.URL + "/missing", Expect: checkspec.Expect{Status: ptr(200)}},
	}}
	a, server, _ := setup(t, lesson)
	login(t, server)

	_, err := run(t, &fakeRunner{}, "", "check", "sample-go-basics/012-users-api")
	if err == nil || !strings.Contains(err.Error(), "--base-url") {
		t.Fatalf("check without a base URL: err = %v", err)
	}
	if len(a.results) != 0 {
		t.Fatalf("a check without a base URL posted %d results", len(a.results))
	}

	out, err := run(t, &fakeRunner{}, "", "check", "sample-go-basics/012-users-api", "--base-url", projectServer.URL+"/")
	if !errors.Is(err, ErrFailed) {
		t.Fatalf("err = %v, want ErrFailed", err)
	}
	steps := a.results[0].Steps
	if !steps[0].Passed || !steps[1].Passed || steps[2].Passed {
		t.Errorf("steps = %+v", steps)
	}
	// A step with no title is named by its request.
	if steps[2].Title != "GET "+projectServer.URL+"/missing" || !strings.Contains(steps[2].Output, "Expected status 200, got 404.") || !strings.Contains(out, "Failed: 1 of 3 steps failed.") {
		t.Errorf("output = %q, step 3 = %+v", out, steps[2])
	}

	// The base URL of the lesson is the default.
	lesson.BaseURL = ptr(projectServer.URL)
	lesson.Steps = lesson.Steps[:2]
	a.lesson = lesson
	if _, err := run(t, &fakeRunner{}, "", "check", "sample-go-basics/012-users-api"); err != nil {
		t.Errorf("check with the base URL of the lesson: %v", err)
	}
}

func TestCheckRunsOnlyTheRunnableSteps(t *testing.T) {
	lesson := helloLesson()
	lesson.Steps = append(lesson.Steps,
		checkspec.Step{Kind: checkspec.KindConfirm, Title: "Have you read the guide?", Options: []string{"Yes"}},
		checkspec.Step{Kind: checkspec.KindRepo, Check: "public-repo"},
	)
	a, server, _ := setup(t, lesson)
	login(t, server)

	fixed := &fakeRunner{outputs: map[string]Output{"go run . hello": {Stdout: "hello\n"}}}
	out, err := run(t, fixed, "", "check", "sample-go-basics/006-local-project")
	if err != nil {
		t.Fatal(err)
	}
	if len(a.results[0].Steps) != 1 || a.results[0].Steps[0].Title != "Say hello" {
		t.Errorf("posted steps = %+v", a.results[0].Steps)
	}
	for _, want := range []string{"Check this yourself, the CLI cannot run it: Have you read the guide?", "Check this yourself, the CLI cannot run it: repo"} {
		if !strings.Contains(out, want) {
			t.Errorf("output %q has no %q", out, want)
		}
	}

	a.lesson.Steps = []checkspec.Step{{Kind: checkspec.KindConfirm, Title: "Done?"}}
	if _, err := run(t, fixed, "", "check", "sample-go-basics/006-local-project"); err == nil || !strings.Contains(err.Error(), "no checks that the CLI can run") {
		t.Errorf("check of a manual lesson: err = %v", err)
	}
}

// loginProject is a small server with a login that sets a cookie.
func loginProject() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil || r.PostForm.Get("email") != "ada@example.com" || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "session_id", Value: "abc123"})
		w.Header().Set("Location", "/account")
		w.WriteHeader(http.StatusFound)
	})
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "session_id=abc123" || r.Header.Get("Origin") == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.Write([]byte(`{"email":"ada@example.com","roles":["admin","user"],"score":7,"id":42}`))
	})
	mux.HandleFunc("GET /api/private", func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "guest" || pass != "secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Write([]byte(`ok`))
	})
	mux.HandleFunc("GET /api/items/{id}", func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{"id": r.PathValue("id")})
	})
	return mux
}

func TestHTTPStepsUseCapturesAndCheckTheResponse(t *testing.T) {
	server := httptest.NewServer(loginProject())
	defer server.Close()
	cookie := checkspec.Capture{From: "header", Header: "Set-Cookie", Regex: `^(session_id=[^;]+)`, Var: "sessionCookie"}
	steps := []checkspec.Step{
		{Kind: checkspec.KindHTTP, Title: "Log in", Method: "POST", URL: "/api/login", BodyFormat: "form", Body: `{"email": "ada@example.com"}`,
			Captures: []checkspec.Capture{cookie},
			// A redirect is a result, not a link to follow.
			Expect: checkspec.Expect{Status: ptr(302), Headers: []checkspec.HeaderCheck{{Name: "location", Op: "equal", Value: "/account"}, {Name: "Set-Cookie", Op: "contain", Value: "session_id="}}}},
		{Kind: checkspec.KindHTTP, Title: "Read the profile", Method: "GET", URL: "${baseURL}/api/me",
			Headers:  map[string]string{"Cookie": "${sessionCookie}", "Origin": "${baseURL}"},
			Captures: []checkspec.Capture{{From: "body", Path: ".id", Var: "userID"}},
			Expect: checkspec.Expect{Status: ptr(200),
				Headers: []checkspec.HeaderCheck{{Name: "X-Frame-Options", Op: "equal", Value: "DENY"}},
				JSONPaths: []checkspec.JSONPath{
					{Path: ".email", Op: "eq", Value: "ada@example.com"},
					{Path: ".roles", Op: "contains", Value: "admin"},
					{Path: ".roles", Op: "notContains", Value: "owner"},
					{Path: ".score", Op: "gt", Value: "5"},
					{Path: ".score", Op: "eq", Value: "7"},
				},
				Jq: []checkspec.JQ{{Query: `.roles | length`, Assertions: []checkspec.JQAssertion{{Op: ">=", Type: "int", Value: float64(2)}}}}}},
		{Kind: checkspec.KindHTTP, Title: "Read the item of the user", Method: "GET", URL: "/api/items/${userID}",
			Expect: checkspec.Expect{Status: ptr(200), JSONPaths: []checkspec.JSONPath{{Path: ".id", Op: "eq", Value: "42"}}, BodyNotContains: []string{"${userID}x"}}},
		{Kind: checkspec.KindHTTP, Title: "Basic auth", Method: "GET", URL: "/api/private", Auth: &checkspec.Auth{Type: "basic", User: "guest", Password: "secret"},
			Expect: checkspec.Expect{Status: ptr(200)}},
	}
	runner := &stepRunner{runner: &fakeRunner{}, http: newHTTPClient(time.Second), baseURL: server.URL, timeout: time.Second, vars: map[string]string{"baseURL": server.URL}}
	for _, step := range steps {
		if got := runner.run(context.Background(), step); !got.Passed {
			t.Errorf("%s failed: %s", step.Title, got.Output)
		}
	}

	// A step that wants a value that no step saved fails with the name.
	missing := checkspec.Step{Kind: checkspec.KindHTTP, Title: "Read with no cookie", Method: "GET", URL: "/api/me", Headers: map[string]string{"Cookie": "${otherCookie}"}}
	got := (&stepRunner{runner: &fakeRunner{}, http: newHTTPClient(time.Second), baseURL: server.URL, timeout: time.Second}).run(context.Background(), missing)
	if got.Passed || !strings.Contains(got.Output, "uses ${otherCookie}, but no earlier step saved it") {
		t.Errorf("missing variable: %+v", got)
	}

	wrong := steps[1]
	wrong.Expect = checkspec.Expect{Status: ptr(200), JSONPaths: []checkspec.JSONPath{{Path: ".email", Op: "eq", Value: "bob@example.com"}, {Path: ".score", Op: "gt", Value: "9"}, {Path: ".nothing | select(. != null)", Op: "eq", Value: "x"}}}
	got = runner.run(context.Background(), wrong)
	for _, want := range []string{`Expected .email to be "bob@example.com", got ada@example.com.`, "Expected .score to be more than 9, got 7.", "Expected the body to have a value at"} {
		if got.Passed || !strings.Contains(got.Output, want) {
			t.Errorf("output %q has no %q", got.Output, want)
		}
	}
}

func TestCLIStepsUseVariablesCapturesAndJQ(t *testing.T) {
	fake := &fakeRunner{outputs: map[string]Output{
		"make-token":            {Stdout: "token=abc42 ready\n"},
		"use abc42 at http://x": {Stdout: "{\"ok\": true, \"names\": [\"a\", \"b\"]}\n"},
		"cat log":               {Stdout: "{\"msg\":\"start\"}\n{\"msg\":\"error validating password\"}\n"},
		"fail":                  {Stderr: "boom: nothing\n", ExitCode: 2},
	}}
	runner := &stepRunner{runner: fake, http: newHTTPClient(time.Second), timeout: time.Second, vars: map[string]string{"baseURL": "http://x"}}
	steps := []checkspec.Step{
		{Kind: checkspec.KindCLI, Title: "Make", Command: "make-token", Captures: []checkspec.Capture{{From: "stdout", Regex: `token=(\w+)`, Var: "token"}}},
		{Kind: checkspec.KindCLI, Title: "Use", Command: "use ${token} at ${baseURL}", Expect: checkspec.Expect{ExitCode: ptr(0), Jq: []checkspec.JQ{
			{Query: ".ok", Assertions: []checkspec.JQAssertion{{Op: "==", Type: "bool", Value: true}}},
			{Query: ".names[]", Assertions: []checkspec.JQAssertion{{Op: "==", Type: "string", Value: "a"}, {Op: "==", Type: "string", Value: "b"}}},
		}}},
		// Many JSON lines are one array.
		{Kind: checkspec.KindCLI, Title: "Log", Command: "cat log", Expect: checkspec.Expect{Jq: []checkspec.JQ{
			{Query: `any(.[]; .msg == "error validating password")`, Assertions: []checkspec.JQAssertion{{Op: "==", Type: "bool", Value: true}}},
			{Query: "length", Assertions: []checkspec.JQAssertion{{Op: "==", Type: "int", Value: float64(2)}}},
		}}},
		{Kind: checkspec.KindCLI, Title: "Fail", Command: "fail", Expect: checkspec.Expect{ExitCode: ptr(2), StderrContainsAll: []string{"boom"}}},
	}
	for _, step := range steps {
		if got := runner.run(context.Background(), step); !got.Passed {
			t.Errorf("%s failed: %s", step.Title, got.Output)
		}
	}

	bad := checkspec.Step{Kind: checkspec.KindCLI, Title: "Bad", Command: "use abc42 at http://x", Expect: checkspec.Expect{Jq: []checkspec.JQ{
		{Query: ".ok", Assertions: []checkspec.JQAssertion{{Op: "==", Type: "bool", Value: false}}},
		{Query: ".names | length", Assertions: []checkspec.JQAssertion{{Op: ">", Type: "int", Value: float64(2)}}},
		{Query: ".names[]", Assertions: []checkspec.JQAssertion{{Op: "==", Type: "string", Value: "a"}, {Op: "==", Type: "string", Value: "b"}, {Op: "==", Type: "string", Value: "c"}}},
		{Query: ".oops |"},
	}}}
	got := runner.run(context.Background(), bad)
	for _, want := range []string{"to give == false, got true.", "to give 3 results, got 2.", "to give > 2, got 2.", "is not valid"} {
		if got.Passed || !strings.Contains(got.Output, want) {
			t.Errorf("output %q has no %q", got.Output, want)
		}
	}
	notJSON := runner.run(context.Background(), checkspec.Step{Kind: checkspec.KindCLI, Command: "make-token", Expect: checkspec.Expect{Jq: []checkspec.JQ{{Query: "."}}}})
	if notJSON.Passed || !strings.Contains(notJSON.Output, "Expected JSON output") {
		t.Errorf("text output: %+v", notJSON)
	}
	noMatch := runner.run(context.Background(), checkspec.Step{Kind: checkspec.KindCLI, Command: "make-token", Captures: []checkspec.Capture{{From: "stdout", Regex: `id=(\d+)`, Var: "id"}}})
	if noMatch.Passed || !strings.Contains(noMatch.Output, "Cannot save ${id}") {
		t.Errorf("capture with no match: %+v", noMatch)
	}
}

func TestCheckComparesEachCondition(t *testing.T) {
	tests := []struct {
		name   string
		expect checkspec.Expect
		out    Output
		fails  []string
	}{
		{"exit code", checkspec.Expect{ExitCode: ptr(2)}, Output{ExitCode: 2}, nil},
		{"wrong exit code", checkspec.Expect{ExitCode: ptr(0)}, Output{ExitCode: 3}, []string{"Expected exit code 0, got 3."}},
		{"contains none", checkspec.Expect{StdoutContainsNone: []string{"panic"}}, Output{Stdout: "panic: oops"}, []string{`not to contain "panic"`}},
		{"equals ignores line ends", checkspec.Expect{StdoutEquals: ptr("a\nb")}, Output{Stdout: "a  \r\nb\n\n"}, nil},
		{"equals", checkspec.Expect{StdoutEquals: ptr("a\nb")}, Output{Stdout: "a\nc\n"}, []string{"Expected the output to be:\na\nb"}},
		{"more than lines", checkspec.Expect{StdoutMoreThanLines: ptr(2)}, Output{Stdout: "1\n2\n3\n"}, nil},
		{"not more than lines", checkspec.Expect{StdoutMoreThanLines: ptr(2)}, Output{Stdout: "1\n2\n"}, []string{"more than 2 lines of output, got 2"}},
		{"stderr", checkspec.Expect{StderrContainsAll: []string{"warn"}}, Output{Stderr: "info"}, []string{`error output to contain "warn"`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problems := check(tt.expect, tt.out)
			if len(problems) != len(tt.fails) {
				t.Fatalf("problems = %q, want %d", problems, len(tt.fails))
			}
			for i, want := range tt.fails {
				if !strings.Contains(problems[i], want) {
					t.Errorf("problem %q has no %q", problems[i], want)
				}
			}
		})
	}
}

func TestShellRunnerRunsInTheFolderAndStopsAtTheTimeLimit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "name.txt"), []byte("lentera"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := ShellRunner{}.Run(context.Background(), dir, "cat name.txt; echo oops >&2; exit 3")
	if err != nil || out != (Output{Stdout: "lentera", Stderr: "oops\n", ExitCode: 3}) {
		t.Errorf("out = %+v, err = %v", out, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := (ShellRunner{}).Run(ctx, dir, "sleep 10"); err == nil {
		t.Error("a command past the time limit did not fail")
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("the runner stopped after %v", time.Since(start))
	}
}

func TestReportCutsLongOutput(t *testing.T) {
	step := checkspec.Step{Kind: checkspec.KindCLI, Command: "yes"}
	got := report(step, Output{Stdout: strings.Repeat("é", outputLimit)}, nil)
	if len(got) > outputLimit+20 || !strings.HasSuffix(got, "[output cut]") {
		t.Errorf("report has %d bytes, ends %q", len(got), got[len(got)-20:])
	}
}
