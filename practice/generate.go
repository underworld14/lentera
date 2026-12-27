package practice

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"app/content"
)

// Languages are the languages that get generated tests, in display order.
var Languages = []string{"go", "python", "typescript"}

// floatTolerance is the largest difference that counts as equal for floats.
// The canonical data rounds floats to two decimals.
const floatTolerance = 0.01

// Generate makes the challenge of one language: a starter file with an empty
// function and a test file from the canonical cases.
func Generate(spec Spec, language string) (content.Challenge, error) {
	switch language {
	case "go":
		return generateGo(spec)
	case "python":
		return generatePython(spec)
	case "typescript":
		if spec.BigInts {
			return content.Challenge{}, fmt.Errorf("%w: an integer does not fit in a JavaScript number", ErrShape)
		}
		return generateTypeScript(spec)
	}
	return content.Challenge{}, fmt.Errorf("practice: unknown language %q", language)
}

// Signature is the function that the learner writes, for the problem page.
func Signature(spec Spec, language string) string {
	switch language {
	case "go":
		return goSignature(spec)
	case "python":
		return pySignature(spec)
	case "typescript":
		return tsSignature(spec)
	}
	return ""
}

func challenge(language string, starter, test content.File, setup, run []string) content.Challenge {
	return content.Challenge{
		Language: language,
		Files: content.Files{
			Starter: []content.File{starter},
			Tests:   []content.File{test},
		},
		Run: content.Run{Setup: setup, Test: run},
	}
}

// words splits a name such as "leapYear", "start_verse" or "number-of" into
// lower-case words.
func words(name string) []string {
	var out []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			out = append(out, strings.ToLower(string(cur)))
			cur = nil
		}
	}
	runes := []rune(name)
	for i, r := range runes {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			flush()
		case unicode.IsUpper(r) && i > 0 && (unicode.IsLower(runes[i-1]) || unicode.IsDigit(runes[i-1])):
			flush()
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	if len(out) == 0 {
		return []string{"value"}
	}
	if unicode.IsDigit([]rune(out[0])[0]) {
		out[0] = "n" + out[0]
	}
	return out
}

func camel(name string, upper bool) string {
	var b strings.Builder
	for i, w := range words(name) {
		if i > 0 || upper {
			w = strings.ToUpper(w[:1]) + w[1:]
		}
		b.WriteString(w)
	}
	return b.String()
}

func snake(name string) string { return strings.Join(words(name), "_") }

// safe adds an underscore to a name that is a keyword of the language or a
// name that the generated test uses.
func safe(name string, reserved []string) string {
	if slices.Contains(reserved, name) {
		return name + "_"
	}
	return name
}

var goReserved = []string{"break", "case", "chan", "const", "continue", "default", "defer", "else",
	"fallthrough", "for", "func", "go", "goto", "if", "import", "interface", "map", "package", "range",
	"return", "select", "struct", "switch", "type", "var", "name", "want", "got", "tc", "t", "cases", "math", "slices"}

var pyReserved = []string{"False", "None", "True", "and", "as", "assert", "async", "await", "break",
	"class", "continue", "def", "del", "elif", "else", "except", "finally", "for", "from", "global",
	"if", "import", "in", "is", "lambda", "nonlocal", "not", "or", "pass", "raise", "return", "try",
	"while", "with", "yield", "case", "json", "pytest"}

var tsReserved = []string{"break", "case", "catch", "class", "const", "continue", "debugger", "default",
	"delete", "do", "else", "enum", "export", "extends", "false", "finally", "for", "function", "if",
	"import", "in", "instanceof", "new", "null", "return", "super", "switch", "this", "throw", "true",
	"try", "typeof", "var", "void", "while", "with", "yield", "let", "static", "implements",
	"interface", "package", "private", "protected", "public", "await", "cases", "failed"}

// --- Go -------------------------------------------------------------------

func goType(k Kind) string {
	switch k {
	case Int:
		return "int"
	case Float:
		return "float64"
	case String:
		return "string"
	case Bool:
		return "bool"
	}
	return "[]" + goType(k.Elem())
}

func goZero(k Kind) string {
	switch k {
	case Int, Float:
		return "0"
	case String:
		return `""`
	case Bool:
		return "false"
	}
	return "nil"
}

func goFunc(spec Spec) string { return safe(camel(spec.Property, true), goReserved) }

func goParams(spec Spec) []string {
	names := make([]string, len(spec.Params))
	for i, p := range spec.Params {
		names[i] = safe(camel(p.Name, false), goReserved)
	}
	return names
}

func goSignature(spec Spec) string {
	names := goParams(spec)
	args := make([]string, len(names))
	for i, p := range spec.Params {
		args[i] = names[i] + " " + goType(p.Kind)
	}
	return fmt.Sprintf("func %s(%s) %s", goFunc(spec), strings.Join(args, ", "), goType(spec.Result))
}

func goLiteral(raw json.RawMessage, k Kind) (string, error) {
	if !k.List() {
		if k == String {
			var s string
			if err := json.Unmarshal(raw, &s); err != nil {
				return "", err
			}
			return fmt.Sprintf("%q", s), nil
		}
		return string(raw), nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return "", err
	}
	parts := make([]string, len(items))
	for i, item := range items {
		s, err := goLiteral(item, k.Elem())
		if err != nil {
			return "", err
		}
		parts[i] = s
	}
	return goType(k) + "{" + strings.Join(parts, ", ") + "}", nil
}

func generateGo(spec Spec) (content.Challenge, error) {
	fn := goFunc(spec)
	names := goParams(spec)
	starter := fmt.Sprintf("package practice\n\n%s {\n\t// Write your code here.\n\treturn %s\n}\n",
		goSignature(spec), goZero(spec.Result))

	imports := []string{"testing"}
	switch {
	case spec.Result == Float || spec.Result == FloatList:
		imports = append(imports, "math")
	case spec.Result.List():
		imports = append(imports, "slices")
	}
	slices.Sort(imports)

	var b strings.Builder
	b.WriteString("package practice\n\nimport (\n")
	for _, imp := range imports {
		fmt.Fprintf(&b, "\t%q\n", imp)
	}
	fmt.Fprintf(&b, ")\n\nfunc Test%s(t *testing.T) {\n\tcases := []struct {\n\t\tname string\n", fn)
	for i, p := range spec.Params {
		fmt.Fprintf(&b, "\t\t%s %s\n", names[i], goType(p.Kind))
	}
	fmt.Fprintf(&b, "\t\twant %s\n\t}{\n", goType(spec.Result))
	for _, c := range spec.Cases {
		fields := []string{fmt.Sprintf("%q", c.Description)}
		for i, arg := range c.Args {
			lit, err := goLiteral(arg, spec.Params[i].Kind)
			if err != nil {
				return content.Challenge{}, err
			}
			fields = append(fields, lit)
		}
		lit, err := goLiteral(c.Expected, spec.Result)
		if err != nil {
			return content.Challenge{}, err
		}
		fields = append(fields, lit)
		fmt.Fprintf(&b, "\t\t{%s},\n", strings.Join(fields, ", "))
	}
	b.WriteString("\t}\n\tfor _, tc := range cases {\n\t\tt.Run(tc.name, func(t *testing.T) {\n")
	args := make([]string, len(names))
	for i, n := range names {
		args[i] = "tc." + n
	}
	call := fmt.Sprintf("%s(%s)", fn, strings.Join(args, ", "))
	fmt.Fprintf(&b, "\t\t\tgot := %s\n", call)
	var differs string
	switch {
	case spec.Result == Float:
		differs = fmt.Sprintf("math.Abs(got-tc.want) > %v", floatTolerance)
	case spec.Result == FloatList:
		differs = fmt.Sprintf("len(got) != len(tc.want) || func() bool {\n\t\t\t\tfor i := range got {\n\t\t\t\t\tif math.Abs(got[i]-tc.want[i]) > %v {\n\t\t\t\t\t\treturn true\n\t\t\t\t\t}\n\t\t\t\t}\n\t\t\t\treturn false\n\t\t\t}()", floatTolerance)
	case spec.Result.List():
		differs = "!slices.Equal(got, tc.want)"
	default:
		differs = "got != tc.want"
	}
	fmt.Fprintf(&b, "\t\t\tif %s {\n\t\t\t\tt.Errorf(\"%s = %%#v, want %%#v\", got, tc.want)\n\t\t\t}\n\t\t})\n\t}\n}\n",
		differs, strings.ReplaceAll(fn+"(...)", `"`, `\"`))

	return challenge("go",
		content.File{Name: "solution.go", Language: "go", Content: starter},
		content.File{Name: "solution_test.go", Language: "go", Content: b.String()},
		[]string{"go mod init practice"},
		[]string{"go test ./..."},
	), nil
}

// --- Python ---------------------------------------------------------------

func pyType(k Kind) string {
	switch k {
	case Int:
		return "int"
	case Float:
		return "float"
	case String:
		return "str"
	case Bool:
		return "bool"
	}
	return "list[" + pyType(k.Elem()) + "]"
}

func pyFunc(spec Spec) string { return safe(snake(spec.Property), pyReserved) }

func pySignature(spec Spec) string {
	args := make([]string, len(spec.Params))
	for i, p := range spec.Params {
		args[i] = safe(snake(p.Name), pyReserved) + ": " + pyType(p.Kind)
	}
	return fmt.Sprintf("def %s(%s) -> %s", pyFunc(spec), strings.Join(args, ", "), pyType(spec.Result))
}

// casesJSON is the cases as a JSON list of description, args and expected.
func casesJSON(spec Spec) (string, error) {
	type out struct {
		Description string            `json:"description"`
		Args        []json.RawMessage `json:"args"`
		Expected    json.RawMessage   `json:"expected"`
	}
	list := make([]out, len(spec.Cases))
	for i, c := range spec.Cases {
		list[i] = out(c)
	}
	b, err := json.MarshalIndent(list, "", "  ")
	return string(b), err
}

func generatePython(spec Spec) (content.Challenge, error) {
	fn := pyFunc(spec)
	starter := fmt.Sprintf("%s:\n    # Write your code here.\n    return None\n", pySignature(spec))
	cases, err := casesJSON(spec)
	if err != nil {
		return content.Challenge{}, err
	}
	// The cases are a JSON string in the test file, so JSON true, false and
	// big numbers stay as they are.
	quoted, _ := json.Marshal(cases)
	want := `case["expected"]`
	if spec.Result == Float || spec.Result == FloatList {
		want = fmt.Sprintf(`pytest.approx(case["expected"], abs=%v)`, floatTolerance)
	}
	test := fmt.Sprintf(`import json

import pytest

from solution import %[1]s

CASES = json.loads(%[2]s)


@pytest.mark.parametrize("case", CASES, ids=[c["description"] for c in CASES])
def test_%[1]s(case):
    assert %[1]s(*case["args"]) == %[3]s
`, fn, quoted, want)
	return challenge("python",
		content.File{Name: "solution.py", Language: "python", Content: starter},
		content.File{Name: "test_solution.py", Language: "python", Content: test},
		nil,
		[]string{"python -m pytest -q -p no:cacheprovider test_solution.py"},
	), nil
}

// --- TypeScript -----------------------------------------------------------

func tsType(k Kind) string {
	switch k {
	case Int, Float:
		return "number"
	case String:
		return "string"
	case Bool:
		return "boolean"
	}
	return tsType(k.Elem()) + "[]"
}

func tsZero(k Kind) string {
	switch k {
	case Int, Float:
		return "0"
	case String:
		return `""`
	case Bool:
		return "false"
	}
	return "[]"
}

func tsFunc(spec Spec) string { return safe(camel(spec.Property, false), tsReserved) }

func tsSignature(spec Spec) string {
	args := make([]string, len(spec.Params))
	for i, p := range spec.Params {
		args[i] = safe(camel(p.Name, false), tsReserved) + ": " + tsType(p.Kind)
	}
	return fmt.Sprintf("export function %s(%s): %s", tsFunc(spec), strings.Join(args, ", "), tsType(spec.Result))
}

func generateTypeScript(spec Spec) (content.Challenge, error) {
	fn := tsFunc(spec)
	starter := fmt.Sprintf("%s {\n  // Write your code here.\n  return %s;\n}\n", tsSignature(spec), tsZero(spec.Result))
	cases, err := casesJSON(spec)
	if err != nil {
		return content.Challenge{}, err
	}
	argTypes := make([]string, len(spec.Params))
	for i, p := range spec.Params {
		argTypes[i] = tsType(p.Kind)
	}
	check := "deepStrictEqual(got, c.expected);"
	switch spec.Result {
	case Float:
		check = fmt.Sprintf("if (Math.abs(got - c.expected) > %v) throw new Error(`got ${got}, want ${c.expected}`);", floatTolerance)
	case FloatList:
		check = fmt.Sprintf("if (got.length !== c.expected.length || got.some((g, i) => Math.abs(g - c.expected[i]) > %v)) throw new Error(`got ${JSON.stringify(got)}, want ${JSON.stringify(c.expected)}`);", floatTolerance)
	}
	test := fmt.Sprintf(`import { deepStrictEqual } from "node:assert/strict";
import { %[1]s } from "./solution.ts";

type Case = { description: string; args: [%[2]s]; expected: %[3]s };

const cases: Case[] = %[4]s;

let failed = 0;
for (const c of cases) {
  try {
    const got = %[1]s(...c.args);
    %[5]s
  } catch (e) {
    failed++;
    console.log(`+"`FAIL ${c.description}\\n${(e as Error).message}`"+`);
  }
}
console.log(`+"`${cases.length - failed} of ${cases.length} cases pass`"+`);
if (failed > 0) process.exit(1);
`, fn, strings.Join(argTypes, ", "), tsType(spec.Result), cases, check)
	return challenge("typescript",
		content.File{Name: "solution.ts", Language: "typescript", Content: starter},
		content.File{Name: "solution.test.ts", Language: "typescript", Content: test},
		nil,
		[]string{"tsx solution.test.ts"},
	), nil
}
