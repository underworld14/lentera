package practice

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"

	"app/models"
	"app/runner"
)

// MaxGrade is the best grade of an explanation.
const MaxGrade = 3

// ExplainSystem is the system prompt of the tutor that grades the
// explanation of a solution.
const ExplainSystem = `You grade a learner's explanation of their own passing solution to a coding problem.
Grade 0: wrong or empty. 1: names what the code does, but not why it works. 2: correct and explains why, but misses an edge case or the cost.
3: correct, explains why it works, the edge cases and the time cost.
Reply with one JSON object and nothing else: {"grade": 0 to 3, "feedback": "two to four short sentences to the learner"}.
Do not give a new solution.`

// ExplainPrompt is the user message with the problem, the code and the
// explanation. The code and the explanation have a length limit.
func ExplainPrompt(p models.PracticeProblem, files []runner.File, text string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Problem: %s\n\n%s\n\nThe passing code:\n", p.Title, cut(p.Statement, 3000))
	left := 6000
	for _, f := range files {
		code := cut(f.Content, left)
		left -= len(code)
		fmt.Fprintf(&b, "\n%s:\n```\n%s\n```\n", f.Name, code)
	}
	fmt.Fprintf(&b, "\nThe explanation of the learner:\n\n%s", text)
	return b.String()
}

func cut(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) > n {
		// Do not end in the middle of a character.
		for n > 0 && !utf8.RuneStart(s[n]) {
			n--
		}
		return s[:n]
	}
	return s
}

// ParseGrade reads the JSON reply of the grading tutor. A grade out of
// range is clamped to 0..MaxGrade.
func ParseGrade(reply string) (int, string, error) {
	var out struct {
		Grade    *float64 `json:"grade"`
		Feedback string   `json:"feedback"`
	}
	if err := json.Unmarshal([]byte(stripFence(reply)), &out); err != nil {
		return 0, "", fmt.Errorf("practice: the grade reply is not JSON: %w", err)
	}
	if out.Grade == nil || strings.TrimSpace(out.Feedback) == "" {
		return 0, "", fmt.Errorf("practice: the grade reply has no grade or feedback")
	}
	grade := min(max(int(*out.Grade+0.5), 0), MaxGrade)
	return grade, strings.TrimSpace(out.Feedback), nil
}
