package practice_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"app/content"
	"app/practice"
	"app/runner"
)

const fixture = "../tests/fixtures/problem-specifications"

func drafts(t *testing.T) (map[string]practice.Draft, practice.Report) {
	t.Helper()
	list, report, err := practice.Import(fixture)
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]practice.Draft{}
	for _, d := range list {
		m[d.Slug] = d
	}
	return m, report
}

func TestImportReadsTheSupportedExercises(t *testing.T) {
	m, report := drafts(t)
	if report.Problems != 7 || report.Imported != 4 {
		t.Fatalf("report = %+v", report)
	}
	for slug, want := range map[string]string{
		"old-one":        "deprecated",
		"no-data":        "no canonical data",
		"two-properties": "more than one property",
	} {
		if !strings.Contains(report.Skipped[slug], want) {
			t.Errorf("skipped %s = %q, want %q", slug, report.Skipped[slug], want)
		}
	}
	if report.DroppedCases != 1 {
		t.Errorf("dropped cases = %d, want 1", report.DroppedCases)
	}
	if report.PerLanguage["go"] != 4 || report.PerLanguage["python"] != 4 || report.PerLanguage["typescript"] != 3 {
		t.Errorf("per language = %v", report.PerLanguage)
	}
	if _, ok := report.SkippedLanguage["typescript"]["big-number"]; !ok {
		t.Errorf("big-number must skip TypeScript: %v", report.SkippedLanguage)
	}

	add := m["add-numbers"]
	if add.Title != "Add Numbers" || !strings.Contains(add.Statement, "A first problem") || !strings.Contains(add.Statement, "Return the sum") {
		t.Errorf("title %q, statement %q", add.Title, add.Statement)
	}
	// The reimplemented case and the error case are left out.
	if len(add.Spec.Cases) != 3 || add.Spec.Cases[0].Description != "small numbers → one and two" {
		t.Errorf("cases = %+v", add.Spec.Cases)
	}
	if got := add.Signatures["go"]; got != "func AddTwo(first int, second int) int" {
		t.Errorf("go signature = %q", got)
	}
	if got := add.Signatures["python"]; got != "def add_two(first: int, second: int) -> int" {
		t.Errorf("python signature = %q", got)
	}
	if got := m["average"].Signatures["typescript"]; got != "export function mean(values: number[]): number" {
		t.Errorf("typescript signature = %q", got)
	}
	if m["average"].Spec.Params[0].Kind != practice.FloatList || m["average"].Spec.Result != practice.Float {
		t.Errorf("average kinds = %+v", m["average"].Spec)
	}
}

func TestProblemInfoGivesConceptsAndRating(t *testing.T) {
	if info := practice.ProblemInfo("leap"); info.Rating != 750 || info.Concepts[0] != "basics" {
		t.Errorf("leap = %+v", info)
	}
	if info := practice.ProblemInfo("add-numbers"); info.Rating != practice.DefaultInfo.Rating || info.Concepts[0] != "basics" {
		t.Errorf("unknown problem = %+v", info)
	}
}

// references are solutions of the fixture problems, written for this test.
var references = map[string]map[string]string{
	"add-numbers": {
		"go":         "package practice\n\nfunc AddTwo(first int, second int) int { return first + second }\n",
		"python":     "def add_two(first, second):\n    return first + second\n",
		"typescript": "export function addTwo(first: number, second: number): number {\n  return first + second;\n}\n",
	},
	"shout": {
		"go":         "package practice\n\nimport \"strings\"\n\nfunc Shout(words []string) []string {\n\tvar out []string\n\tfor _, w := range words {\n\t\tout = append(out, strings.ToUpper(w))\n\t}\n\treturn out\n}\n",
		"python":     "def shout(words):\n    return [w.upper() for w in words]\n",
		"typescript": "export function shout(words: string[]): string[] {\n  return words.map((w) => w.toUpperCase());\n}\n",
	},
	"average": {
		"go":         "package practice\n\nfunc Mean(values []float64) float64 {\n\ts := 0.0\n\tfor _, v := range values {\n\t\ts += v\n\t}\n\treturn s / float64(len(values))\n}\n",
		"python":     "def mean(values):\n    return sum(values) / len(values)\n",
		"typescript": "export function mean(values: number[]): number {\n  return values.reduce((a, b) => a + b, 0) / values.length;\n}\n",
	},
	"big-number": {
		"go":     "package practice\n\nfunc Double(value int) int { return 2 * value }\n",
		"python": "def double(value):\n    return 2 * value\n",
	},
}

// TestGeneratedTestsInTheSandbox runs the generated tests of each fixture
// problem in the real sandbox: the reference passes, and the starter fails
// in a way that Verify accepts.
func TestGeneratedTestsInTheSandbox(t *testing.T) {
	if os.Getenv("LENTERA_DOCKER_TESTS") != "1" {
		t.Skip("set LENTERA_DOCKER_TESTS=1 to run the sandbox tests")
	}
	// The runner tests restart their own container in parallel, so this
	// test uses a container of its own.
	name := os.Getenv("SANDBOX_CONTAINER")
	if name == "" {
		name = "lentera-sandbox-test"
	}
	name += "-practice"
	sb := &runner.Docker{Image: "lentera-runner:latest", Container: name, Memory: "512m", PIDs: 256}
	ctx := context.Background()
	m, _ := drafts(t)
	for slug, langs := range references {
		for lang, ref := range langs {
			ch := m[slug].Challenges[lang]
			t.Run(slug+"/"+lang, func(t *testing.T) {
				ok, why, err := practice.Verify(ctx, sb, ch)
				if err != nil || !ok {
					t.Fatalf("verify: %v %s", err, why)
				}
				v, err := runner.Check(ctx, sb, &ch, []runner.File{{Name: ch.Files.Starter[0].Name, Content: ref}})
				if err != nil || !v.Pass() {
					t.Fatalf("reference: %v %+v", err, v)
				}
			})
		}
	}

	// A test that the starter passes is weak, so Verify rejects it.
	weak := m["add-numbers"].Challenges["python"]
	weak.Files.Starter = []content.File{{Name: "solution.py", Content: references["add-numbers"]["python"]}}
	if ok, why, err := practice.Verify(ctx, sb, weak); err != nil || ok || !strings.Contains(why, "passes") {
		t.Errorf("weak test: %v %v %q", ok, err, why)
	}
}

func TestParseCanonicalRefusesUnsupportedShapes(t *testing.T) {
	for name, data := range map[string]string{
		"nested list":  `{"cases":[{"description":"a","property":"f","input":{"x":[[1]]},"expected":1}]}`,
		"object value": `{"cases":[{"description":"a","property":"f","input":{"x":{"y":1}},"expected":1}]}`,
		"other keys":   `{"cases":[{"description":"a","property":"f","input":{"x":1},"expected":1},{"description":"b","property":"f","input":{"y":1},"expected":1}]}`,
		"too big":      `{"cases":[{"description":"a","property":"f","input":{"x":99999999999999999999},"expected":1}]}`,
	} {
		if _, err := practice.ParseCanonical("x", []byte(data)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	spec, err := practice.ParseCanonical("x", []byte(`{"cases":[
		{"description":"a","property":"f","input":{"x":[]},"expected":2},
		{"description":"b","property":"f","input":{"x":[1]},"expected":2.5},
		{"description":"c","property":"f","input":{"x":[3]},"expected":9007199254740993}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Params[0].Kind != practice.IntList || spec.Result != practice.Float || !spec.BigInts {
		t.Errorf("spec = %+v", spec)
	}
}
