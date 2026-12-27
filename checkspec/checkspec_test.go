package checkspec_test

import (
	"encoding/json"
	"strings"
	"testing"

	"lentera/checkspec"
)

// The sample has the shapes of the real files: a null title, headers, auth,
// a form body, captures, the response conditions, and the manual kinds.
const sample = `{
 "course": "sample",
 "lessons": [{
  "lessonId": "006-local-project", "title": "Local project", "family": "lentera-run",
  "baseUrl": "http://localhost:8080", "ignored": ["a line"], "solutionText": "not read",
  "steps": [
   {"kind": "cli", "title": "Say hello", "command": "go run . hello",
    "captures": [{"from": "stdout", "regex": "id=(\\d+)", "var": "id"}], "collapsedLines": 3,
    "expect": {"exitCode": 0, "stdoutContainsAll": ["hello"], "stdoutContainsNone": ["panic"],
               "stdoutEquals": null, "stdoutMoreThanLines": 2, "stderrContainsAll": ["warn"],
               "jq": [{"query": ".ok", "assertions": [{"op": "==", "text": "bool == true", "type": "bool", "value": true}]}]}},
   {"kind": "http", "title": null, "method": "POST", "url": "/api/login",
    "headers": {"Cookie": "${sessionCookie}"}, "auth": {"type": "basic", "user": "guest", "password": "guest"},
    "bodyFormat": "form", "body": "{\"email\": \"ada@example.com\"}",
    "captures": [{"from": "header", "header": "Set-Cookie", "regex": "^(session_id=[^;]+)", "var": "sessionCookie"}],
    "expect": {"status": 302, "bodyContains": ["Welcome"], "bodyNotContains": [],
               "headers": [{"name": "Location", "op": "equal", "value": "/account"}],
               "jsonPaths": [{"op": "gt", "path": ".count", "value": "0"}], "jq": []}},
   {"kind": "confirm", "title": "Did you finish?", "options": ["Yes"]},
   {"kind": "transcript", "title": null, "transcriptContains": ["kubectl", "get"],
    "expect": {"exitCode": 0, "stdoutContainsAll": [], "stdoutContainsNone": [], "stdoutEquals": null, "stdoutMoreThanLines": null, "jq": []}},
   {"kind": "repo", "title": "Public repo", "check": "public-repo"},
   {"kind": "input", "title": null, "rule": "contain", "values": ["x"]},
   {"kind": "interview", "title": "Interview", "prompt": "Explain.", "criteria": ["One"]},
   {"kind": "quiz", "title": "Pick one", "options": ["a", "b"]}
  ],
  "unparsed": ["one line"], "needs": ["docker"]
 }]
}`

func TestDecodeTheRealShapes(t *testing.T) {
	var f checkspec.File
	if err := json.Unmarshal([]byte(sample), &f); err != nil {
		t.Fatal(err)
	}
	l := f.Lessons[0]
	if l.BaseURL == nil || *l.BaseURL != "http://localhost:8080" || len(l.Needs) != 1 || len(l.Unparsed) != 1 || len(l.Steps) != 8 {
		t.Errorf("lesson = %+v", l)
	}

	cli := l.Steps[0]
	if cli.Kind != checkspec.KindCLI || cli.Command != "go run . hello" || cli.Captures[0].Var != "id" {
		t.Errorf("cli step = %+v", cli)
	}
	if cli.Expect.ExitCode == nil || *cli.Expect.ExitCode != 0 {
		t.Errorf("exitCode 0 must not be lost: %+v", cli.Expect)
	}
	if cli.Expect.StdoutEquals != nil || cli.Expect.StdoutMoreThanLines == nil || *cli.Expect.StdoutMoreThanLines != 2 || cli.Expect.StderrContainsAll[0] != "warn" {
		t.Errorf("cli expect = %+v", cli.Expect)
	}
	if jq := cli.Expect.Jq; len(jq) != 1 || jq[0].Query != ".ok" || jq[0].Assertions[0].Value != true || jq[0].Assertions[0].Type != "bool" {
		t.Errorf("jq = %+v", jq)
	}

	h := l.Steps[1]
	if h.Kind != checkspec.KindHTTP || h.Method != "POST" || h.URL != "/api/login" || h.Title != "" || h.Headers["Cookie"] != "${sessionCookie}" {
		t.Errorf("http step = %+v", h)
	}
	if h.Auth == nil || h.Auth.User != "guest" || h.BodyFormat != "form" || h.Captures[0].Header != "Set-Cookie" {
		t.Errorf("http request = %+v", h)
	}
	if h.Expect.Status == nil || *h.Expect.Status != 302 || h.Expect.Headers[0].Op != "equal" || h.Expect.JSONPaths[0].Op != "gt" || h.Expect.ExitCode != nil {
		t.Errorf("http expect = %+v", h.Expect)
	}
}

func TestRunnableAndManualSteps(t *testing.T) {
	var f checkspec.File
	if err := json.Unmarshal([]byte(sample), &f); err != nil {
		t.Fatal(err)
	}
	l := f.Lessons[0]
	if got := len(l.RunnableSteps()); got != 2 {
		t.Errorf("runnable steps = %d, want 2", got)
	}
	manual := l.ManualSteps()
	if len(manual) != 6 {
		t.Fatalf("manual steps = %d, want 6", len(manual))
	}
	// A kind that this module does not know is manual.
	if (checkspec.Kind("hologram")).Runnable() || !checkspec.KindCLI.Runnable() || !checkspec.KindHTTP.Runnable() || checkspec.KindInterview.Runnable() {
		t.Error("Kind.Runnable is wrong")
	}
	labels := []string{"Did you finish?", "Run in your terminal: kubectl get", "Public repo", "Enter your answer in the lesson.", "Interview", "Pick one"}
	for i, want := range labels {
		if got := manual[i].Label(); got != want {
			t.Errorf("label %d = %q, want %q", i, got, want)
		}
	}
	if got := l.Steps[1].Label(); got != "POST /api/login" {
		t.Errorf("label of an http step with no title = %q", got)
	}
	long := checkspec.Step{Kind: checkspec.KindCLI, Command: strings.Repeat("é", 900)}
	if n := len([]rune(long.Label())); n != 300 {
		t.Errorf("a long label has %d characters, want 300", n)
	}
}

func TestNeedsBaseURL(t *testing.T) {
	step := func(kind checkspec.Kind, command, url string, headers map[string]string) checkspec.Lesson {
		return checkspec.Lesson{Steps: []checkspec.Step{{Kind: kind, Command: command, URL: url, Headers: headers}}}
	}
	tests := []struct {
		name   string
		lesson checkspec.Lesson
		want   bool
	}{
		{"cli step", step(checkspec.KindCLI, "go build", "", nil), false},
		{"cli step with the variable", step(checkspec.KindCLI, "curl ${baseURL}/health", "", nil), true},
		{"relative url", step(checkspec.KindHTTP, "", "/healthz", nil), true},
		{"empty url is the base URL", step(checkspec.KindHTTP, "", "", nil), true},
		{"absolute url", step(checkspec.KindHTTP, "", "http://localhost:8080/healthz", nil), false},
		{"variable in the url", step(checkspec.KindHTTP, "", "${baseURL}/healthz", nil), true},
		{"variable in a header", step(checkspec.KindHTTP, "", "http://localhost:8080/", map[string]string{"Origin": "${baseURL}"}), true},
		{"manual step", step(checkspec.KindConfirm, "", "/x", nil), false},
	}
	for _, tt := range tests {
		if got := tt.lesson.NeedsBaseURL(); got != tt.want {
			t.Errorf("%s: NeedsBaseURL = %v, want %v", tt.name, got, tt.want)
		}
	}
}
