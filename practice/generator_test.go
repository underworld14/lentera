package practice_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"app/models"
	"app/practice"
	"app/runner"
)

// New test file: the problem generator of LEN-056 and LEN-059 is new.

// countAbove is a generator reply as the LLM gives it. The input keys keep
// their order, because the order gives the parameters. Only the case
// "equal does not count" fails when > becomes >=.
func countAbove(reference string) string {
	b, _ := json.Marshal(map[string]any{
		"title":     "Tall plants",
		"statement": "Count the plants of the garden that are taller than the limit.",
		"property":  "countAbove",
		"cases": []map[string]any{
			{"description": "empty list", "input": json.RawMessage(`{"values": [], "limit": 3}`), "expected": 0},
			{"description": "all below", "input": json.RawMessage(`{"values": [1, 2], "limit": 5}`), "expected": 0},
			{"description": "one above", "input": json.RawMessage(`{"values": [1, 9], "limit": 5}`), "expected": 1},
			{"description": "equal does not count", "input": json.RawMessage(`{"values": [5, 6], "limit": 5}`), "expected": 1},
			{"description": "negative numbers", "input": json.RawMessage(`{"values": [-3, -1, 2], "limit": -2}`), "expected": 2},
			{"description": "all above", "input": json.RawMessage(`{"values": [7, 8, 9], "limit": 0}`), "expected": 3},
		},
		"reference": reference,
	})
	return string(b)
}

var countAboveRefs = map[string]string{
	"go":         "package practice\n\nfunc CountAbove(values []int, limit int) int {\n\tcount := 0\n\tfor _, v := range values {\n\t\tif v > limit {\n\t\t\tcount = count + 1\n\t\t}\n\t}\n\treturn count\n}\n",
	"python":     "def count_above(values, limit):\n    count = 0\n    for v in values:\n        if v > limit:\n            count = count + 1\n    return count\n",
	"typescript": "export function countAbove(values: number[], limit: number): number {\n  let count = 0;\n  for (const v of values) {\n    if (v > limit) {\n      count += 1;\n    }\n  }\n  return count;\n}\n",
}

func TestParseGeneratedMakesTheTestsAndKeepsTheReference(t *testing.T) {
	for lang, ref := range countAboveRefs {
		g, err := practice.ParseGenerated("```json\n"+countAbove(ref)+"\n```", lang)
		if err != nil {
			t.Fatalf("%s: %v", lang, err)
		}
		ch := g.Challenge()
		if len(g.Spec.Cases) != 6 || len(g.Cases) != 6 || len(g.Hash) != 64 || g.Slug != "gen-"+g.Hash[:12] {
			t.Errorf("%s: draft = %+v", lang, g.Draft)
		}
		if ch.Files.Solution[0].Name != ch.Files.Starter[0].Name || ch.Files.Solution[0].Content != ref {
			t.Errorf("%s: solution = %+v", lang, ch.Files.Solution)
		}
	}
	// A Go reference with no package line gets one.
	g, err := practice.ParseGenerated(countAbove("func CountAbove(values []int, limit int) int { return 0 }"), "go")
	if err != nil || !strings.HasPrefix(g.Challenge().Files.Solution[0].Content, "package practice\n") {
		t.Errorf("go without package: %v", err)
	}
}

func TestParseGeneratedRejectsBadReplies(t *testing.T) {
	ref := countAboveRefs["go"]
	var few map[string]any
	_ = json.Unmarshal([]byte(countAbove(ref)), &few)
	few["cases"] = few["cases"].([]any)[:3]
	fewJSON, _ := json.Marshal(few)
	var errorCase map[string]any
	_ = json.Unmarshal([]byte(countAbove(ref)), &errorCase)
	errorCase["cases"].([]any)[0].(map[string]any)["expected"] = map[string]any{"error": "no plants"}
	errorJSON, _ := json.Marshal(errorCase)

	for name, reply := range map[string]string{
		"not json":     "Here is a problem: ...",
		"no reference": countAbove(""),
		"few cases":    string(fewJSON),
		"error case":   string(errorJSON),
		"object value": strings.Replace(countAbove(ref), `"limit":3}`, `"limit":{"x":3}}`, 1),
	} {
		_, err := practice.ParseGenerated(reply, "go")
		r, ok := errors.AsType[*practice.Rejection](err)
		if !ok || r.Code != practice.RejectBadJSON {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestHashAndOverlapIgnoreOrderNamesAndDescriptions(t *testing.T) {
	a, _ := practice.ParseGenerated(countAbove(countAboveRefs["go"]), "go")
	renamed := strings.NewReplacer(`"countAbove"`, `"tallPlants"`, `"empty list"`, `"no plants"`).Replace(countAbove(countAboveRefs["go"]))
	b, err := practice.ParseGenerated(renamed, "go")
	if err != nil {
		t.Fatal(err)
	}
	reversed := slices.Clone(b.Cases)
	slices.Reverse(reversed)
	if a.Hash != b.Hash || a.Hash != practice.HashKeys(reversed) {
		t.Errorf("hash differs: %s %s", a.Hash, b.Hash)
	}
	if got := practice.Overlap(a.Cases, a.Cases[:3]); got != 0.5 {
		t.Errorf("overlap = %v, want 0.5", got)
	}
	if got := practice.Overlap(a.Cases, nil); got != 0 {
		t.Errorf("overlap with nothing = %v", got)
	}
}

func TestMutantsChangeCodeButNotStringsOrComments(t *testing.T) {
	src := "package practice\n\n// a < b + 1\nfunc F(xs []int) int {\n\tn := 0\n\tfor i := 0; i < len(xs); i++ {\n\t\tif xs[i] != 2 && \"<\" != \"x-1\" {\n\t\t\tn = n + xs[i]\n\t\t}\n\t}\n\treturn n * 1e-3\n}\n"
	mutants := practice.Mutants("go", src)
	if len(mutants) < 5 || len(mutants) > practice.MaxMutants {
		t.Fatalf("%d mutants", len(mutants))
	}
	for _, want := range []string{"i <= len(xs)", "n := 1", "n = n - xs[i]", "xs[i] == 2", "xs[i] != 3"} {
		if !slices.ContainsFunc(mutants, func(m string) bool { return strings.Contains(m, want) }) {
			t.Errorf("no mutant with %q", want)
		}
	}
	for _, m := range mutants {
		if !strings.Contains(m, "// a < b + 1") || !strings.Contains(m, `"<" != "x-1"`) && !strings.Contains(m, `"<" == "x-1"`) ||
			!strings.Contains(m, "1e-3") || strings.Contains(m, "i+++") || strings.Contains(m, "i--") {
			t.Errorf("bad mutant:\n%s", m)
		}
	}
	// Arrows, === and template strings in TypeScript.
	ts := practice.Mutants("typescript", "export const f = (x: number) => `${x < 1}` + (x === 2 ? 1 : 0);\n")
	if !slices.ContainsFunc(ts, func(m string) bool { return strings.Contains(m, "x !== 2") }) ||
		slices.ContainsFunc(ts, func(m string) bool { return strings.Contains(m, "=>=") || strings.Contains(m, "x <= 1") }) {
		t.Errorf("typescript mutants = %q", ts)
	}
}

func TestFailingCasesReadsEachLanguage(t *testing.T) {
	g, _ := practice.ParseGenerated(countAbove(countAboveRefs["go"]), "go")
	for lang, output := range map[string]string{
		"go":         "--- FAIL: TestCountAbove (0.00s)\n    --- FAIL: TestCountAbove/equal_does_not_count (0.00s)\nFAIL",
		"python":     "F.....\nFAILED test_solution.py::test_count_above[equal does not count] - assert 2 == 1\n1 failed, 5 passed in 0.02s",
		"typescript": "FAIL equal does not count\nExpected values to be strictly deep-equal\n5 of 6 cases pass",
	} {
		if got := practice.FailingCases(lang, output, g.Spec); !slices.Equal(got, []string{"equal does not count"}) {
			t.Errorf("%s: %q", lang, got)
		}
	}
}

func TestParseGradeClampsTheGrade(t *testing.T) {
	for reply, want := range map[string]int{
		`{"grade": 2, "feedback": "Good."}`:  2,
		`{"grade": 7, "feedback": "Good."}`:  3,
		`{"grade": -1, "feedback": "Good."}`: 0,
		`{"grade": 2.6, "feedback": "Ok."}`:  3,
	} {
		grade, feedback, err := practice.ParseGrade(reply)
		if err != nil || grade != want || feedback == "" {
			t.Errorf("%s: %d %q %v", reply, grade, feedback, err)
		}
	}
	for _, bad := range []string{`no json`, `{"feedback": "x"}`, `{"grade": 1}`} {
		if _, _, err := practice.ParseGrade(bad); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

// TestGeneratedProblemInTheSandbox checks one generated draft in each
// language in the real sandbox: the reference passes, the tests kill at
// least MinKilled mutants, and the Review AI variant fails one test only.
func TestGeneratedProblemInTheSandbox(t *testing.T) {
	if os.Getenv("LENTERA_DOCKER_TESTS") != "1" {
		t.Skip("set LENTERA_DOCKER_TESTS=1 to run the sandbox tests")
	}
	name := os.Getenv("SANDBOX_CONTAINER")
	if name == "" {
		name = "lentera-sandbox-test"
	}
	sb := &runner.Docker{Image: "lentera-runner:latest", Container: name + "-generator", Memory: "512m", PIDs: 256}
	ctx := context.Background()
	for lang, ref := range countAboveRefs {
		t.Run(lang, func(t *testing.T) {
			g, err := practice.ParseGenerated(countAbove(ref), lang)
			if err != nil {
				t.Fatal(err)
			}
			checked, err := practice.CheckGenerated(ctx, sb, g)
			if err != nil {
				t.Fatal(err)
			}
			if checked.Killed < practice.MinKilled || checked.ReviewAI == nil || checked.ReviewAI.TargetTest != "equal does not count" {
				t.Fatalf("checked = %+v %+v", checked, checked.ReviewAI)
			}
			t.Logf("%s: %d killed, %d survived, %d invalid", lang, checked.Killed, checked.Survived, checked.Invalid)
		})
	}

	// A reference that fails and tests that kill too few mutants are
	// rejected.
	wrong, _ := practice.ParseGenerated(countAbove(strings.Replace(countAboveRefs["python"], "v > limit", "v >= limit", 1)), "python")
	if _, err := practice.CheckGenerated(ctx, sb, wrong); !isRejection(err, practice.RejectReferenceFails) {
		t.Errorf("wrong reference: %v", err)
	}
}

func isRejection(err error, code string) bool {
	r, ok := errors.AsType[*practice.Rejection](err)
	return ok && r.Code == code
}

// No explain test file exists: this checks the cut of the prompt text.
func TestExplainPromptCutsOnACharacterBoundary(t *testing.T) {
	// The limit of 3000 bytes falls inside the two-byte character that starts at byte 2999.
	p := models.PracticeProblem{Title: "T", Statement: "a" + strings.Repeat("é", 2000)}
	files := []runner.File{{Name: "solution.go", Content: "a" + strings.Repeat("é", 4000)}}
	prompt := practice.ExplainPrompt(p, files, "text")
	if !utf8.ValidString(prompt) {
		t.Error("the prompt has a broken UTF-8 character")
	}
}
