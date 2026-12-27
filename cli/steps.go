package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"lentera/checkspec"
)

// outputLimit keeps the posted output of a step below the 20000 character
// limit of the CLI API.
const outputLimit = 16000

// Output is what a step printed and how it ended.
type Output struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// response is the answer of the project to an http step.
type response struct {
	Status int
	Header http.Header
	Body   string
}

// Runner runs the command of a cli step in the project folder.
type Runner interface {
	Run(ctx context.Context, dir, command string) (Output, error)
}

// ShellRunner runs a command with the shell of the learner's machine.
type ShellRunner struct{}

func (ShellRunner) Run(ctx context.Context, dir, command string) (Output, error) {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = dir
	var stdout, stderr capped
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	// A command that starts a child keeps the pipes open after a timeout.
	// WaitDelay stops the wait.
	cmd.WaitDelay = 2 * time.Second
	err := cmd.Run()
	out := Output{Stdout: stdout.String(), Stderr: stderr.String()}
	if ctx.Err() != nil {
		return out, fmt.Errorf("the command did not stop in time")
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		out.ExitCode = exit.ExitCode()
		return out, nil
	}
	return out, err
}

// capped keeps the first 1 MB that a command prints.
type capped struct{ bytes.Buffer }

func (c *capped) Write(p []byte) (int, error) {
	if room := 1<<20 - c.Len(); room > 0 {
		c.Buffer.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

// stepRunner runs the steps of one lesson, in order. A step can save a part
// of its output in a variable that the next steps use as ${name}.
type stepRunner struct {
	runner  Runner
	http    *http.Client
	dir     string
	baseURL string
	timeout time.Duration
	vars    map[string]string
}

// newHTTPClient returns a client that does not follow redirects, because a
// step can check the redirect itself.
func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:       timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func (s *stepRunner) run(ctx context.Context, step checkspec.Step) checkspec.StepResult {
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	var out Output
	var res *response
	var err error
	switch step.Kind {
	case checkspec.KindCLI:
		// The shell reads a variable that no step saved, such as ${HOME}.
		command, _ := s.expand(step.Command)
		out, err = s.runner.Run(ctx, s.dir, command)
	case checkspec.KindHTTP:
		out, res, err = s.request(ctx, step)
	default:
		err = fmt.Errorf("this CLI cannot run a step of kind %q. Update the CLI", step.Kind)
	}
	var problems []string
	if err != nil {
		problems = []string{err.Error()}
	} else {
		if step.Kind == checkspec.KindHTTP {
			problems = s.checkResponse(step.Expect, *res)
		} else {
			problems = append(check(step.Expect, out), s.checkJSON(step.Expect, out.Stdout)...)
		}
		problems = append(problems, s.save(step, out, res)...)
	}
	return checkspec.StepResult{Title: step.Label(), Passed: len(problems) == 0, Output: report(step, out, problems)}
}

var variable = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)\}`)

// expand replaces each ${name} that a step saved. It returns the names that
// it did not find, and leaves their text as it is.
func (s *stepRunner) expand(text string) (string, []string) {
	var missing []string
	text = variable.ReplaceAllStringFunc(text, func(match string) string {
		name := match[2 : len(match)-1]
		if value, ok := s.vars[name]; ok {
			return value
		}
		missing = append(missing, name)
		return match
	})
	return text, missing
}

// request sends the request of an http step. The body of the response is
// the stdout of the step.
func (s *stepRunner) request(ctx context.Context, step checkspec.Step) (Output, *response, error) {
	var missing []string
	expand := func(text string) string {
		text, m := s.expand(text)
		missing = append(missing, m...)
		return text
	}
	method := strings.ToUpper(cmpOr(step.Method, http.MethodGet))
	target := expand(step.URL)
	body := expand(step.Body)
	headers := map[string]string{}
	for name, value := range step.Headers {
		headers[name] = expand(value)
	}
	if len(missing) > 0 {
		slices.Sort(missing)
		return Output{}, nil, fmt.Errorf("this step uses ${%s}, but no earlier step saved it", strings.Join(slices.Compact(missing), "}, ${"))
	}
	if !checkspec.IsAbsoluteURL(target) {
		if s.baseURL == "" {
			return Output{}, nil, errors.New("this step needs a base URL. Run the check again with --base-url")
		}
		target = strings.TrimRight(s.baseURL, "/") + "/" + strings.TrimLeft(target, "/")
	}

	var reader io.Reader
	contentType := ""
	switch {
	case body == "":
	case step.BodyFormat == "form":
		form, err := formBody(step.Body, s.expand)
		if err != nil {
			return Output{}, nil, err
		}
		reader, contentType = strings.NewReader(form), "application/x-www-form-urlencoded"
	default:
		reader, contentType = strings.NewReader(body), "application/json"
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return Output{}, nil, fmt.Errorf("the URL %q is not valid: %w", target, err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	for name, value := range headers {
		if strings.EqualFold(name, "Host") {
			req.Host = value
			continue
		}
		req.Header.Set(name, value)
	}
	if a := step.Auth; a != nil && strings.EqualFold(a.Type, "basic") {
		req.SetBasicAuth(a.User, a.Password)
	}

	httpRes, err := s.http.Do(req)
	if err != nil {
		return Output{}, nil, fmt.Errorf("cannot reach %s. Start the project first: %w", target, errors.Unwrap(err))
	}
	defer httpRes.Body.Close()
	data, err := io.ReadAll(io.LimitReader(httpRes.Body, 1<<20))
	if err != nil {
		return Output{}, nil, fmt.Errorf("read the response of %s: %w", target, err)
	}
	res := &response{Status: httpRes.StatusCode, Header: httpRes.Header, Body: string(data)}
	out := Output{Stdout: res.Body, Stderr: fmt.Sprintf("%s %s: %s\n", method, target, httpRes.Status)}
	return out, res, nil
}

// formBody makes the form fields of an http step from its JSON body. The
// JSON body is an object of text values.
func formBody(raw string, expand func(string) (string, []string)) (string, error) {
	var fields map[string]any
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return "", fmt.Errorf("the form body of this step is not a JSON object: %w", err)
	}
	form := url.Values{}
	for name, value := range fields {
		text, missing := expand(stringify(value))
		if len(missing) > 0 {
			return "", fmt.Errorf("this step uses ${%s}, but no earlier step saved it", strings.Join(missing, "}, ${"))
		}
		form.Set(name, text)
	}
	return form.Encode(), nil
}

func cmpOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// check returns the conditions of a cli step that out does not meet. The jq
// conditions are in checkJSON.
func check(expect checkspec.Expect, out Output) []string {
	var problems []string
	if expect.ExitCode != nil && out.ExitCode != *expect.ExitCode {
		problems = append(problems, fmt.Sprintf("Expected exit code %d, got %d.", *expect.ExitCode, out.ExitCode))
	}
	for _, want := range expect.StdoutContainsAll {
		if !strings.Contains(out.Stdout, want) {
			problems = append(problems, fmt.Sprintf("Expected the output to contain %q.", want))
		}
	}
	for _, unwanted := range expect.StdoutContainsNone {
		if strings.Contains(out.Stdout, unwanted) {
			problems = append(problems, fmt.Sprintf("Expected the output not to contain %q.", unwanted))
		}
	}
	for _, want := range expect.StderrContainsAll {
		if !strings.Contains(out.Stderr, want) {
			problems = append(problems, fmt.Sprintf("Expected the error output to contain %q.", want))
		}
	}
	if expect.StdoutEquals != nil && normalize(out.Stdout) != normalize(*expect.StdoutEquals) {
		problems = append(problems, fmt.Sprintf("Expected the output to be:\n%s", *expect.StdoutEquals))
	}
	if expect.StdoutMoreThanLines != nil {
		if n := lineCount(out.Stdout); n <= *expect.StdoutMoreThanLines {
			problems = append(problems, fmt.Sprintf("Expected more than %d lines of output, got %d.", *expect.StdoutMoreThanLines, n))
		}
	}
	return problems
}

// checkResponse returns the conditions of an http step that the response
// does not meet.
func (s *stepRunner) checkResponse(expect checkspec.Expect, res response) []string {
	var problems []string
	if expect.Status != nil && res.Status != *expect.Status {
		problems = append(problems, fmt.Sprintf("Expected status %d, got %d.", *expect.Status, res.Status))
	}
	want := func(text string) string {
		text, missing := s.expand(text)
		if len(missing) > 0 {
			problems = append(problems, fmt.Sprintf("This check uses ${%s}, but no earlier step saved it.", strings.Join(missing, "}, ${")))
		}
		return text
	}
	for _, text := range expect.BodyContains {
		if text = want(text); !strings.Contains(res.Body, text) {
			problems = append(problems, fmt.Sprintf("Expected the body to contain %q.", text))
		}
	}
	for _, text := range expect.BodyNotContains {
		if text = want(text); strings.Contains(res.Body, text) {
			problems = append(problems, fmt.Sprintf("Expected the body not to contain %q.", text))
		}
	}
	for _, h := range expect.Headers {
		value := want(h.Value)
		values := res.Header.Values(h.Name)
		if len(values) == 0 {
			problems = append(problems, fmt.Sprintf("Expected the header %s, but the response has none.", h.Name))
			continue
		}
		var met bool
		switch h.Op {
		case "equal":
			met = slices.Contains(values, value)
		case "contain":
			met = slices.ContainsFunc(values, func(v string) bool { return strings.Contains(v, value) })
		default:
			problems = append(problems, fmt.Sprintf("This CLI cannot compare a header with %q. Update the CLI.", h.Op))
			continue
		}
		if !met {
			problems = append(problems, fmt.Sprintf("Expected the header %s to %s %q, got %q.", h.Name, h.Op, value, strings.Join(values, ", ")))
		}
	}
	if len(expect.JSONPaths) > 0 || len(expect.Jq) > 0 {
		input, err := parseJSON(res.Body)
		if err != nil {
			return append(problems, "Expected a JSON body: "+err.Error())
		}
		for _, p := range expect.JSONPaths {
			if problem := checkPath(p, want(p.Value), input); problem != "" {
				problems = append(problems, problem)
			}
		}
		problems = append(problems, checkJQ(expect.Jq, input)...)
	}
	return problems
}

// checkJSON returns the jq conditions of a cli step. The input is the JSON
// that the command printed. Many JSON values, one on each line, make an
// array, as jq --slurp does.
func (s *stepRunner) checkJSON(expect checkspec.Expect, stdout string) []string {
	if len(expect.Jq) == 0 {
		return nil
	}
	input, err := parseJSON(stdout)
	if err != nil {
		return []string{"Expected JSON output: " + err.Error()}
	}
	return checkJQ(expect.Jq, input)
}

// save keeps the values that the step captures for the steps after it.
func (s *stepRunner) save(step checkspec.Step, out Output, res *response) []string {
	var problems []string
	for _, c := range step.Captures {
		value, err := capture(c, out, res)
		if err != nil {
			problems = append(problems, fmt.Sprintf("Cannot save ${%s}: %v.", c.Var, err))
			continue
		}
		if s.vars == nil {
			s.vars = map[string]string{}
		}
		s.vars[c.Var] = value
	}
	return problems
}

func capture(c checkspec.Capture, out Output, res *response) (string, error) {
	var candidates []string
	switch {
	case c.From == "stdout":
		candidates = []string{out.Stdout}
	case c.From == "header" && res != nil:
		candidates = res.Header.Values(c.Header)
		if len(candidates) == 0 {
			return "", fmt.Errorf("the response has no header %s", c.Header)
		}
	case c.From == "body" && res != nil && c.Path != "":
		input, err := parseJSON(res.Body)
		if err != nil {
			return "", err
		}
		results, err := runJQ(c.Path, input)
		if err != nil || len(results) == 0 || results[0] == nil {
			return "", fmt.Errorf("the body has no value at %s", c.Path)
		}
		candidates = []string{stringify(results[0])}
	case c.From == "body" && res != nil:
		candidates = []string{res.Body}
	default:
		return "", fmt.Errorf("this CLI cannot read %q", c.From)
	}
	if c.Regex == "" {
		return candidates[0], nil
	}
	re, err := regexp.Compile(c.Regex)
	if err != nil {
		return "", fmt.Errorf("the pattern is not valid: %w", err)
	}
	for _, text := range candidates {
		if m := re.FindStringSubmatch(text); m != nil {
			return m[len(m)-1], nil
		}
	}
	return "", fmt.Errorf("no text matches the pattern %s", c.Regex)
}

// normalize ignores line endings and spaces at the end of lines and of the
// output, as the sandbox check does.
func normalize(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t\r")
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n")
}

func lineCount(s string) int {
	s = normalize(s)
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

// report is the output of a step that the lesson page shows: the problems
// first, then what the step printed.
func report(step checkspec.Step, out Output, problems []string) string {
	var b strings.Builder
	for _, p := range problems {
		b.WriteString(p + "\n")
	}
	if len(problems) > 0 {
		b.WriteString("\n")
	}
	switch step.Kind {
	case checkspec.KindHTTP:
		b.WriteString(step.Request() + "\n")
	default:
		b.WriteString("$ " + step.Command + "\n")
	}
	b.WriteString(out.Stdout)
	if out.Stderr != "" {
		if out.Stdout != "" && !strings.HasSuffix(out.Stdout, "\n") {
			b.WriteString("\n")
		}
		b.WriteString(out.Stderr)
	}
	if step.Kind == checkspec.KindCLI && len(problems) > 0 {
		b.WriteString("\nexit code " + strconv.Itoa(out.ExitCode) + "\n")
	}
	return cut(strings.TrimRight(b.String(), "\n"))
}

func cut(s string) string {
	if len(s) <= outputLimit {
		return s
	}
	return strings.ToValidUTF8(s[:outputLimit], "") + "\n[output cut]"
}
