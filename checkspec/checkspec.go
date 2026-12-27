// Package checkspec holds the check types of lessons. The platform and the
// learner CLI import this module, so both read cli-checks/<slug>.json with
// the same types. docs/content-schema.md describes the file.
package checkspec

import (
	"net/url"
	"strings"
)

// Kind tells how a step works.
type Kind string

const (
	// KindCLI runs Command in a shell in the project folder.
	KindCLI Kind = "cli"
	// KindHTTP sends a request to the project. A relative URL needs a base URL.
	KindHTTP Kind = "http"

	// The kinds below are manual. The CLI cannot run them. The learner
	// ticks them on the lesson page, and they do not block completion.
	KindInterview  Kind = "interview"
	KindRepo       Kind = "repo"
	KindQuiz       Kind = "quiz"
	KindConfirm    Kind = "confirm"
	KindInput      Kind = "input"
	KindTranscript Kind = "transcript"
)

// Runnable tells if the CLI can run a step of this kind. A kind that this
// package does not know is manual.
func (k Kind) Runnable() bool { return k == KindCLI || k == KindHTTP }

// BaseURLVariable is the variable that a step uses for the base URL.
const BaseURLVariable = "${baseURL}"

// File is cli-checks/<slug>.json.
type File struct {
	Course  string   `json:"course"`
	Lessons []Lesson `json:"lessons"`
}

// Lesson holds the checks of one lesson. The file also has the fields
// "ignored" and "solutionText". The platform does not read them.
type Lesson struct {
	LessonID string   `json:"lessonId"`
	Title    string   `json:"title"`
	Family   string   `json:"family"`
	BaseURL  *string  `json:"baseUrl"`
	Steps    []Step   `json:"steps"`
	Unparsed []string `json:"unparsed"`
	Needs    []string `json:"needs"`
}

// Step is one check. A cli step uses Command and the stdout fields of
// Expect. An http step uses Method, URL, Headers, Auth, BodyFormat, Body
// and the response fields of Expect. The other kinds are manual and use
// only the fields below the line "manual".
type Step struct {
	Kind  Kind   `json:"kind"`
	Title string `json:"title"`

	Command string `json:"command,omitempty"`

	Method     string            `json:"method,omitempty"`
	URL        string            `json:"url,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Auth       *Auth             `json:"auth,omitempty"`
	BodyFormat string            `json:"bodyFormat,omitempty"` // json | form
	Body       string            `json:"body,omitempty"`

	Expect   Expect    `json:"expect"`
	Captures []Capture `json:"captures,omitempty"`

	// manual
	Prompt             string   `json:"prompt,omitempty"`
	Criteria           []string `json:"criteria,omitempty"`
	Options            []string `json:"options,omitempty"`
	Rule               string   `json:"rule,omitempty"`
	Values             []string `json:"values,omitempty"`
	Check              string   `json:"check,omitempty"`
	File               string   `json:"file,omitempty"`
	Workflow           string   `json:"workflow,omitempty"`
	Status             string   `json:"status,omitempty"`
	Head               string   `json:"head,omitempty"`
	Base               string   `json:"base,omitempty"`
	Branch             string   `json:"branch,omitempty"`
	TranscriptContains []string `json:"transcriptContains,omitempty"`
}

// Auth is the basic authentication of an http step.
type Auth struct {
	Type     string `json:"type"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// Capture saves a part of the output of a step in a variable. Later steps
// use it as ${Var}. From is "stdout" for a cli step, and "header" or "body"
// for an http step. Path is a jq path in a JSON body. Regex has one group
// that holds the value. Without Path and Regex, the whole value is saved.
type Capture struct {
	From   string `json:"from"`
	Header string `json:"header,omitempty"`
	Path   string `json:"path,omitempty"`
	Regex  string `json:"regex,omitempty"`
	Var    string `json:"var"`
}

// Expect holds the conditions that a step must meet. A nil pointer or an
// empty list means that the condition is not used.
type Expect struct {
	// cli
	ExitCode            *int     `json:"exitCode"`
	StdoutContainsAll   []string `json:"stdoutContainsAll"`
	StdoutContainsNone  []string `json:"stdoutContainsNone"`
	StdoutEquals        *string  `json:"stdoutEquals"`
	StdoutMoreThanLines *int     `json:"stdoutMoreThanLines"`
	StderrContainsAll   []string `json:"stderrContainsAll,omitempty"`

	// http
	Status          *int          `json:"status"`
	BodyContains    []string      `json:"bodyContains"`
	BodyNotContains []string      `json:"bodyNotContains"`
	Headers         []HeaderCheck `json:"headers"`
	JSONPaths       []JSONPath    `json:"jsonPaths"`

	// Jq is for the stdout of a cli step and for the body of an http step.
	Jq []JQ `json:"jq"`
}

// HeaderCheck compares a response header. Op is "equal" or "contain". A
// header with many values meets the check when one value meets it.
type HeaderCheck struct {
	Name  string `json:"name"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// JSONPath compares the first result of the jq expression Path on the JSON
// body. Op is "eq", "contains", "notContains" or "gt". Value is always text:
// the result is also made into text for a comparison, except for "gt".
type JSONPath struct {
	Path  string `json:"path"`
	Op    string `json:"op"`
	Value string `json:"value"`
}

// JQ runs Query on the JSON output. The Nth result of the query must meet
// the Nth assertion.
type JQ struct {
	Query      string        `json:"query"`
	Assertions []JQAssertion `json:"assertions"`
}

// JQAssertion compares one result of a jq query. Op is "==", ">=", ">" or
// "<". Type is "bool", "string" or "int". Text is the same condition for a
// reader.
type JQAssertion struct {
	Op    string `json:"op"`
	Type  string `json:"type"`
	Value any    `json:"value"`
	Text  string `json:"text,omitempty"`
}

// Result is the body that the CLI posts after it runs the steps of one
// lesson. It holds one StepResult for each runnable step, in the order of
// Lesson.RunnableSteps. The server decides if the lesson passed.
type Result struct {
	Steps []StepResult `json:"steps"`
}

// StepResult is the outcome of one step on the learner's machine.
type StepResult struct {
	Title  string `json:"title"`
	Passed bool   `json:"passed"`
	Output string `json:"output"`
}

// Label is the text that names the step on the lesson page, in the CLI and
// in a posted StepResult. Some steps have no title.
func (s Step) Label() string {
	label := strings.TrimSpace(s.Title)
	if label == "" {
		switch s.Kind {
		case KindCLI:
			label = s.Command
		case KindHTTP:
			label = s.Request()
		case KindTranscript:
			label = "Run in your terminal: " + strings.Join(s.TranscriptContains, " ")
		case KindInput:
			label = "Enter your answer in the lesson."
		default:
			label = string(s.Kind)
		}
	}
	// The API refuses a title of more than 500 characters.
	if r := []rune(label); len(r) > maxLabel {
		label = string(r[:maxLabel-3]) + "..."
	}
	return label
}

const maxLabel = 300

// Request is the method and the URL of an http step, as the learner reads
// them.
func (s Step) Request() string {
	method := s.Method
	if method == "" {
		method = "GET"
	}
	return method + " " + s.URL
}

// NeedsBaseURL tells if the step needs a base URL: an http step with a
// relative URL, or a step that uses ${baseURL}.
func (s Step) NeedsBaseURL() bool {
	switch s.Kind {
	case KindCLI:
		return strings.Contains(s.Command, BaseURLVariable)
	case KindHTTP:
		if strings.Contains(s.Body, BaseURLVariable) || strings.Contains(s.URL, BaseURLVariable) {
			return true
		}
		for _, v := range s.Headers {
			if strings.Contains(v, BaseURLVariable) {
				return true
			}
		}
		return !IsAbsoluteURL(s.URL)
	}
	return false
}

// RunnableSteps returns the steps that the CLI runs, in order.
func (l Lesson) RunnableSteps() []Step {
	var steps []Step
	for _, s := range l.Steps {
		if s.Kind.Runnable() {
			steps = append(steps, s)
		}
	}
	return steps
}

// ManualSteps returns the steps that the learner ticks on the lesson page.
func (l Lesson) ManualSteps() []Step {
	var steps []Step
	for _, s := range l.Steps {
		if !s.Kind.Runnable() {
			steps = append(steps, s)
		}
	}
	return steps
}

// NeedsBaseURL tells if a runnable step of the lesson needs a base URL. Such
// a lesson needs a base URL from the lesson or from --base-url.
func (l Lesson) NeedsBaseURL() bool {
	for _, s := range l.RunnableSteps() {
		if s.NeedsBaseURL() {
			return true
		}
	}
	return false
}

// IsAbsoluteURL tells if target has a scheme and a host.
func IsAbsoluteURL(target string) bool {
	u, err := url.Parse(target)
	return err == nil && u.Scheme != "" && u.Host != ""
}
