package practice

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"app/content"
	"app/models"
)

// Limits of a generated problem.
const (
	MinCases = 4
	MaxCases = 30
	// MinKilled is the number of mutants that the tests must kill.
	MinKilled = 3
	// OverlapLimit is the largest share of the cases of a new problem that
	// can also be cases of one existing problem.
	OverlapLimit = 0.5
)

// Reject codes of a generation. The generations table keeps the code, so
// the reasons can be counted.
const (
	RejectOffline        = "offline"
	RejectLLMError       = "llm_error"
	RejectBadJSON        = "bad_json"
	RejectBudget         = "budget"
	RejectDisabled       = "disabled"
	RejectDuplicate      = "duplicate"
	RejectOverlap        = "overlap"
	RejectReferenceFails = "reference_fails"
	RejectWeakTests      = "weak_tests"
)

// Rejection stops a generation with a code and a reason for the learner.
type Rejection struct {
	Code   string
	Reason string
}

func (r *Rejection) Error() string { return "practice: " + r.Code + ": " + r.Reason }

func reject(code, format string, args ...any) *Rejection {
	return &Rejection{Code: code, Reason: fmt.Sprintf(format, args...)}
}

var (
	patterns = []string{
		"a running total", "counting with a map", "two pointers", "a sliding window",
		"prefix sums", "sorting first", "a greedy choice", "a step-by-step simulation",
		"parsing a string", "a small state machine", "a nested loop over pairs",
		"building a new list", "early return", "min and max tracking",
	}
	themes = []string{
		"a library", "a bakery", "space travel", "a small farm", "a music playlist",
		"weather readings", "a train timetable", "a game score board", "a garden",
		"a shop stock list", "a school timetable", "a parking lot", "a bike race",
		"a recipe book", "an aquarium", "a mail room",
	}
	constraints = []string{
		"the input can be empty", "the numbers can be negative",
		"the result must keep the input order", "the input can have duplicates",
		"the text can have upper and lower case letters", "do it in one pass",
		"a value can be zero", "the input can have only one item",
		"ties must go to the first item", "spaces at the ends do not count",
	}
)

// RandomMix gives a random pattern, theme and constraint for a concept.
// intn gives a random number in [0, n).
func RandomMix(concept string, intn func(n int) int) models.GenerationMix {
	return models.GenerationMix{
		Concept:    concept,
		Pattern:    patterns[intn(len(patterns))],
		Theme:      themes[intn(len(themes))],
		Constraint: constraints[intn(len(constraints))],
	}
}

// GeneratorSystem is the system prompt of the problem generator.
const GeneratorSystem = `You write short coding practice problems. Reply with one JSON object and nothing else:
{"title": string, "statement": string (Markdown, 80 to 250 words, with one example),
 "property": string (the function name in camelCase, for example "countVowels"),
 "cases": [{"description": string (short and unique), "input": {name: value, ...}, "expected": value}],
 "reference": string (the full source of a correct solution file)}
Rules:
- One function. Each case has the same input keys in the same order. The keys are the parameter names, in order.
- Values are only integers, floats, strings, booleans, or flat lists of one of these. No null, no objects, no nested lists.
- Give 6 to 20 cases. Include edge cases. No case expects an error.
- The reference passes all cases. Go: "package practice" with the exported function (for example CountVowels) and Go types (int, float64, string, bool, []int ...). Python: a function in snake_case (count_vowels). TypeScript: "export function countVowels(...)" with types.`

// GeneratorPrompt is the user message for one generation.
func GeneratorPrompt(mix models.GenerationMix, language string) string {
	return fmt.Sprintf("Language: %s\nConcept: %s\nPattern: %s\nStory theme: %s\nConstraint: %s\nWrite a new problem that uses the concept and the pattern, tells a story in the theme, and has the constraint.",
		language, mix.Concept, mix.Pattern, mix.Theme, mix.Constraint)
}

type generatedJSON struct {
	Title     string `json:"title"`
	Statement string `json:"statement"`
	Property  string `json:"property"`
	Cases     []struct {
		Description string          `json:"description"`
		Input       json.RawMessage `json:"input"`
		Expected    json.RawMessage `json:"expected"`
	} `json:"cases"`
	Reference string `json:"reference"`
}

// Generated is one problem draft from the generator, with the tests in one
// language and the reference solution in Challenge.Files.Solution.
type Generated struct {
	Draft
	Language string
	Hash     string
	Cases    []string
}

// Challenge is the challenge of the generated language.
func (g Generated) Challenge() content.Challenge { return g.Challenges[g.Language] }

// ParseGenerated reads the JSON reply of the generator and makes the tests
// for the language. It returns a *Rejection when the reply is not usable.
func ParseGenerated(reply, language string) (Generated, error) {
	var raw generatedJSON
	if err := json.Unmarshal([]byte(stripFence(reply)), &raw); err != nil {
		return Generated{}, reject(RejectBadJSON, "the reply is not a JSON object: %v", err)
	}
	switch {
	case strings.TrimSpace(raw.Title) == "", strings.TrimSpace(raw.Statement) == "":
		return Generated{}, reject(RejectBadJSON, "the title or the statement is empty")
	case strings.TrimSpace(raw.Reference) == "":
		return Generated{}, reject(RejectBadJSON, "the reference solution is empty")
	case len(raw.Cases) < MinCases || len(raw.Cases) > MaxCases:
		return Generated{}, reject(RejectBadJSON, "%d cases, not %d to %d", len(raw.Cases), MinCases, MaxCases)
	}

	type canonicalCase struct {
		Description string          `json:"description"`
		Property    string          `json:"property"`
		Input       json.RawMessage `json:"input"`
		Expected    json.RawMessage `json:"expected"`
	}
	doc := struct {
		Cases []canonicalCase `json:"cases"`
	}{}
	seen := map[string]bool{}
	for _, c := range raw.Cases {
		d := strings.TrimSpace(c.Description)
		if d == "" || seen[d] {
			return Generated{}, reject(RejectBadJSON, "a case description is empty or used twice: %q", d)
		}
		seen[d] = true
		doc.Cases = append(doc.Cases, canonicalCase{Description: d, Property: raw.Property, Input: c.Input, Expected: c.Expected})
	}
	data, _ := json.Marshal(doc)
	spec, err := ParseCanonical("generated", data)
	if err != nil {
		return Generated{}, reject(RejectBadJSON, "%s", reason(err))
	}
	switch {
	case spec.Dropped > 0:
		return Generated{}, reject(RejectBadJSON, "%d cases expect an error", spec.Dropped)
	case len(spec.Cases) != len(raw.Cases):
		return Generated{}, reject(RejectBadJSON, "some cases were left out")
	case spec.BigInts && language == "typescript":
		return Generated{}, reject(RejectBadJSON, "an integer is too big for TypeScript")
	}
	ch, err := Generate(spec, language)
	if err != nil {
		return Generated{}, reject(RejectBadJSON, "%s", reason(err))
	}

	ref := stripFence(raw.Reference) + "\n"
	if language == "go" && !strings.HasPrefix(strings.TrimSpace(ref), "package ") {
		ref = "package practice\n\n" + ref
	}
	starter := ch.Files.Starter[0]
	ch.Files.Solution = []content.File{{Name: starter.Name, Language: starter.Language, Content: ref}}

	keys := CaseKeys(spec)
	hash := HashKeys(keys)
	spec.Slug = "gen-" + hash[:12]
	return Generated{
		Draft: Draft{
			Slug: spec.Slug, Title: strings.TrimSpace(raw.Title), Statement: strings.TrimSpace(raw.Statement),
			Spec:       spec,
			Challenges: map[string]content.Challenge{language: ch},
			Signatures: map[string]string{language: Signature(spec, language)},
		},
		Language: language, Hash: hash, Cases: keys,
	}, nil
}

// stripFence removes a Markdown code fence around the text. Some models
// add one even in JSON mode.
func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[i+1:]
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "```"))
}

// CaseKeys gives one key per case: the compact JSON of the inputs and the
// expected result. Descriptions and the function name do not count, so a
// renamed copy of a problem has the same keys.
func CaseKeys(spec Spec) []string {
	keys := make([]string, len(spec.Cases))
	for i, c := range spec.Cases {
		args, _ := json.Marshal(c.Args)
		keys[i] = compact(args) + "=>" + compact(c.Expected)
	}
	return keys
}

func compact(raw []byte) string {
	var b bytes.Buffer
	if err := json.Compact(&b, raw); err != nil {
		return string(raw)
	}
	return b.String()
}

// HashKeys is the normalized hash of a set of case keys: the order of the
// cases does not change it.
func HashKeys(keys []string) string {
	sorted := slices.Clone(keys)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	sum := sha256.Sum256([]byte(strings.Join(sorted, "\n")))
	return hex.EncodeToString(sum[:])
}

// Overlap is the share of the keys of a new problem that are also keys of
// an existing problem.
func Overlap(new, existing []string) float64 {
	if len(new) == 0 {
		return 0
	}
	have := make(map[string]bool, len(existing))
	for _, k := range existing {
		have[k] = true
	}
	shared := 0
	for _, k := range new {
		if have[k] {
			shared++
		}
	}
	return float64(shared) / float64(len(new))
}

// TargetRating is the problem rating that gives a user with the rating the
// expected success TargetSuccess.
func TargetRating(user float64) float64 {
	return math.Round(user + 400*math.Log10((1-TargetSuccess)/TargetSuccess))
}
