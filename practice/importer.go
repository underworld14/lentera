package practice

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"app/content"
)

// Source and License go on each imported problem. The Exercism problem
// specifications use the MIT license.
const (
	ExercismSource  = "exercism/problem-specifications"
	ExercismLicense = "MIT"
)

// Draft is one problem that Import read. The bank keeps it until the sandbox
// verifies its languages.
type Draft struct {
	Slug       string
	Title      string
	Statement  string
	Concepts   []string
	Rating     float64
	Spec       Spec
	Challenges map[string]content.Challenge
	Signatures map[string]string
}

// Report counts what Import did.
type Report struct {
	Problems int
	Imported int
	// Skipped is the reason for each problem that has no generated test.
	Skipped map[string]string
	// SkippedLanguage is the reason for each language that a problem does
	// not get, keyed by language and slug.
	SkippedLanguage map[string]map[string]string
	// PerLanguage counts the imported problems of each language.
	PerLanguage map[string]int
	// DroppedCases counts the cases that expect an error.
	DroppedCases int
}

// Import reads the exercises folder of a problem-specifications clone.
// Deprecated exercises and exercises with no canonical data are skipped.
func Import(dir string) ([]Draft, Report, error) {
	report := Report{
		Skipped:         map[string]string{},
		SkippedLanguage: map[string]map[string]string{},
		PerLanguage:     map[string]int{},
	}
	if _, err := os.Stat(filepath.Join(dir, "LICENSE")); err != nil {
		return nil, report, fmt.Errorf("practice: %s is not a problem-specifications folder: %w", dir, err)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "exercises"))
	if err != nil {
		return nil, report, err
	}
	var drafts []Draft
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		slug := e.Name()
		report.Problems++
		d, err := readExercise(filepath.Join(dir, "exercises", slug), slug)
		if err != nil {
			report.Skipped[slug] = reason(err)
			continue
		}
		report.DroppedCases += d.Spec.Dropped
		for _, lang := range Languages {
			ch, err := Generate(d.Spec, lang)
			if err != nil {
				if report.SkippedLanguage[lang] == nil {
					report.SkippedLanguage[lang] = map[string]string{}
				}
				report.SkippedLanguage[lang][slug] = reason(err)
				continue
			}
			d.Challenges[lang] = ch
			d.Signatures[lang] = Signature(d.Spec, lang)
			report.PerLanguage[lang]++
		}
		if len(d.Challenges) == 0 {
			report.Skipped[slug] = "no language"
			continue
		}
		report.Imported++
		drafts = append(drafts, d)
	}
	sort.Slice(drafts, func(i, j int) bool { return drafts[i].Slug < drafts[j].Slug })
	return drafts, report, nil
}

func reason(err error) string {
	return strings.TrimPrefix(err.Error(), "practice: ")
}

var deprecated = regexp.MustCompile(`(?m)^\s*deprecated\s*=\s*true`)
var titleLine = regexp.MustCompile(`(?m)^title\s*=\s*"(.*)"\s*$`)

func readExercise(dir, slug string) (Draft, error) {
	meta, _ := os.ReadFile(filepath.Join(dir, "metadata.toml"))
	if deprecated.Match(meta) || exists(filepath.Join(dir, ".deprecated")) {
		return Draft{}, errors.New("deprecated")
	}
	data, err := os.ReadFile(filepath.Join(dir, "canonical-data.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Draft{}, errors.New("no canonical data")
	}
	if err != nil {
		return Draft{}, err
	}
	spec, err := ParseCanonical(slug, data)
	if err != nil {
		return Draft{}, err
	}
	title := slug
	if m := titleLine.FindSubmatch(meta); m != nil {
		title = string(m[1])
	}
	statement, err := statementOf(dir)
	if err != nil {
		return Draft{}, err
	}
	info := ProblemInfo(slug)
	return Draft{
		Slug: slug, Title: title, Statement: statement,
		Concepts: info.Concepts, Rating: info.Rating, Spec: spec,
		Challenges: map[string]content.Challenge{},
		Signatures: map[string]string{},
	}, nil
}

// statementOf joins the introduction and the instructions (or the older
// description) of an exercise.
func statementOf(dir string) (string, error) {
	var parts []string
	for _, name := range []string{"introduction.md", "instructions.md"} {
		if b, err := os.ReadFile(filepath.Join(dir, name)); err == nil {
			parts = append(parts, strings.TrimSpace(string(b)))
		}
	}
	if len(parts) < 2 {
		if b, err := os.ReadFile(filepath.Join(dir, "description.md")); err == nil {
			parts = append(parts, strings.TrimSpace(string(b)))
		}
	}
	if len(parts) == 0 {
		return "", errors.New("no instructions")
	}
	return strings.Join(parts, "\n\n"), nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
