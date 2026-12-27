package practice

import (
	"context"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"app/models"
	"app/runner"
)

// MaxMutants is the most site mutants that one check runs. The empty
// starter runs too, as a separate check.
const MaxMutants = 8

// Mutants makes buggy copies of a reference solution: a flipped comparison,
// an integer literal plus one, and a + changed to - (or - to +). Strings and
// comments do not change. The copies of each kind take turns, so a short
// list has all kinds.
func Mutants(language, source string) []string {
	code := codeMask(language, source)
	var compares, literals, signs []string
	add := func(list *[]string, at, n int, with string) {
		*list = append(*list, source[:at]+with+source[at+n:])
	}
	for i := 0; i < len(source); i++ {
		if !code[i] {
			continue
		}
		if op, with := comparison(source, i, language); op != "" {
			add(&compares, i, len(op), with)
			i += len(op) - 1
			continue
		}
		if c := source[i]; (c == '+' || c == '-') && binarySign(source, i) {
			with := "-"
			if c == '-' {
				with = "+"
			}
			add(&signs, i, 1, with)
			continue
		}
		if end := intLiteral(source, i); end > i {
			n, err := strconv.Atoi(source[i:end])
			if err == nil {
				add(&literals, i, end-i, strconv.Itoa(n+1))
			}
			i = end - 1
		}
	}

	var out []string
	seen := map[string]bool{source: true}
	for i := 0; len(out) < MaxMutants; i++ {
		more := false
		for _, list := range [][]string{compares, literals, signs} {
			if i < len(list) {
				more = true
				if m := list[i]; !seen[m] && len(out) < MaxMutants {
					seen[m] = true
					out = append(out, m)
				}
			}
		}
		if !more {
			break
		}
	}
	return out
}

var flips = []struct{ op, with string }{
	{"===", "!=="}, {"!==", "==="},
	{"<=", "<"}, {">=", ">"}, {"==", "!="}, {"!=", "=="},
	{"<", "<="}, {">", ">="},
}

// comparison finds a comparison operator at i and its flipped form. Shifts,
// arrows, channel operators and assignments do not count.
func comparison(s string, i int, language string) (string, string) {
	for _, f := range flips {
		if !strings.HasPrefix(s[i:], f.op) {
			continue
		}
		if len(f.op) == 3 && language != "typescript" {
			continue
		}
		prev, next := at(s, i-1), at(s, i+len(f.op))
		if strings.ContainsRune("<>=!-", rune(prev)) || strings.ContainsRune("<>=-", rune(next)) {
			return "", ""
		}
		return f.op, f.with
	}
	return "", ""
}

// binarySign tells that the + or - at i is a binary operator: an operand
// comes before it, and it is not ++, --, +=, -=, -> or an exponent.
func binarySign(s string, i int) bool {
	next := at(s, i+1)
	if next == '+' || next == '-' || next == '=' || next == '>' || at(s, i-1) == s[i] {
		return false
	}
	j := i - 1
	for j >= 0 && (s[j] == ' ' || s[j] == '\t') {
		j--
	}
	if j < 0 {
		return false
	}
	p := s[j]
	if p == ')' || p == ']' {
		return true
	}
	if !identChar(p) {
		return false
	}
	start := j
	for start > 0 && identChar(s[start-1]) {
		start--
	}
	// 1e-5 is one number.
	exponent := (p == 'e' || p == 'E') && j == i-1 && unicode.IsDigit(rune(s[start]))
	return !exponent
}

// intLiteral gives the end of a decimal integer literal that starts at i,
// or i when none starts there.
func intLiteral(s string, i int) int {
	if !unicode.IsDigit(rune(s[i])) || identChar(at(s, i-1)) || at(s, i-1) == '.' {
		return i
	}
	// The exponent of 1e-3 is not a literal of its own.
	if sign := at(s, i-1); (sign == '-' || sign == '+') && (at(s, i-2) == 'e' || at(s, i-2) == 'E') && unicode.IsDigit(rune(at(s, i-3))) {
		return i
	}
	end := i
	for end < len(s) && unicode.IsDigit(rune(s[end])) {
		end++
	}
	if next := at(s, end); next == '.' || identChar(next) {
		return i
	}
	return end
}

func identChar(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func at(s string, i int) byte {
	if i < 0 || i >= len(s) {
		return 0
	}
	return s[i]
}

// codeMask marks the bytes of the source that are code, not strings or
// comments.
func codeMask(language, s string) []bool {
	mask := make([]bool, len(s))
	hash := language == "python"
	for i := 0; i < len(s); {
		rest := s[i:]
		var end int
		switch {
		case hash && rest[0] == '#', !hash && strings.HasPrefix(rest, "//"):
			end = strings.IndexByte(rest, '\n')
		case !hash && strings.HasPrefix(rest, "/*"):
			if end = strings.Index(rest[2:], "*/"); end >= 0 {
				end += 4
			}
		case hash && (strings.HasPrefix(rest, `"""`) || strings.HasPrefix(rest, "'''")):
			if end = strings.Index(rest[3:], rest[:3]); end >= 0 {
				end += 6
			}
		case rest[0] == '"' || rest[0] == '\'' || rest[0] == '`' && !hash:
			end = quoted(rest)
		default:
			mask[i] = true
			i++
			continue
		}
		if end < 0 {
			end = len(rest)
		}
		i += max(end, 1)
	}
	return mask
}

// quoted gives the length of the string literal at the start of s.
func quoted(s string) int {
	q := s[0]
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '\\' && q != '`':
			i++
		case s[i] == q:
			return i + 1
		}
	}
	return -1
}

var failLines = map[string]*regexp.Regexp{
	"go":         regexp.MustCompile(`(?m)^\s*--- FAIL: Test\w+/(\S+)`),
	"python":     regexp.MustCompile(`(?m)^FAILED [^\[\n]+\[(.*?)\](?: - .*)?$`),
	"typescript": regexp.MustCompile(`(?m)^FAIL (.+)$`),
}

// FailingCases reads the descriptions of the failed cases from the test
// output of a generated challenge.
func FailingCases(language, output string, spec Spec) []string {
	re := failLines[language]
	if re == nil {
		return nil
	}
	byName := map[string]string{}
	for _, c := range spec.Cases {
		name := c.Description
		if language == "go" {
			name = strings.Map(func(r rune) rune {
				if unicode.IsSpace(r) {
					return '_'
				}
				return r
			}, name)
		}
		byName[name] = c.Description
	}
	var out []string
	seen := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(output, -1) {
		name := strings.TrimSpace(m[1])
		if d, ok := byName[name]; ok {
			name = d
		}
		if !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// Checked is the result of the sandbox check of a generated problem.
type Checked struct {
	// Killed counts the mutants that the tests fail, Survived the mutants
	// that pass, and Invalid the mutants that do not build.
	Killed, Survived, Invalid int
	// ReviewAI is the first killed site mutant for which only one test
	// fails. It is nil when no mutant fits.
	ReviewAI *models.ReviewAI
}

// CheckGenerated runs a generated problem in the sandbox: the reference
// must pass the tests, the empty starter must not pass them, and the tests
// must fail at least MinKilled mutants of the reference. The starter does
// not count as a mutant. It returns a *Rejection when the problem is not
// good enough.
func CheckGenerated(ctx context.Context, sb runner.Sandbox, g Generated) (Checked, error) {
	var res Checked
	ch := g.Challenge()
	ref := ch.Files.Solution[0]
	verdict, err := runner.Check(ctx, sb, &ch, []runner.File{{Name: ref.Name, Content: ref.Content}})
	if err != nil {
		return res, err
	}
	if !verdict.Pass() {
		return res, reject(RejectReferenceFails, "the reference solution does not pass the tests (%s): %s",
			verdict.Outcome, firstLines(verdict.Output, 8))
	}

	starter, err := runner.Check(ctx, sb, &ch, []runner.File{{Name: ref.Name, Content: ch.Files.Starter[0].Content}})
	if err != nil {
		return res, err
	}
	if starter.Pass() {
		return res, reject(RejectWeakTests, "the empty starter passes the tests")
	}

	mutants := Mutants(g.Language, ref.Content)
	for _, code := range mutants {
		verdict, err := runner.Check(ctx, sb, &ch, []runner.File{{Name: ref.Name, Content: code}})
		if err != nil {
			return res, err
		}
		switch {
		case verdict.Outcome == runner.TimedOut,
			verdict.Outcome == runner.Failed && testsRan[g.Language].MatchString(verdict.Output):
			res.Killed++
			if failing := FailingCases(g.Language, verdict.Output, g.Spec); res.ReviewAI == nil && len(failing) == 1 {
				res.ReviewAI = &models.ReviewAI{Language: g.Language, Code: code, TargetTest: failing[0]}
			}
		case verdict.Pass():
			res.Survived++
		default:
			res.Invalid++
		}
	}
	if res.Killed < MinKilled {
		return res, reject(RejectWeakTests, "the tests fail only %d of %d mutants (%d pass, %d do not build), need %d",
			res.Killed, len(mutants), res.Survived, res.Invalid, MinKilled)
	}
	return res, nil
}

// BugLine gives the number, from 1, of the line where code differs from
// the reference. A mutant changes one site, so one line differs. It gives
// 0 when the line counts differ or no line differs.
func BugLine(reference, code string) int {
	ref := strings.Split(strings.ReplaceAll(reference, "\r\n", "\n"), "\n")
	got := strings.Split(strings.ReplaceAll(code, "\r\n", "\n"), "\n")
	if len(ref) != len(got) {
		return 0
	}
	for i := range ref {
		if ref[i] != got[i] {
			return i + 1
		}
	}
	return 0
}
