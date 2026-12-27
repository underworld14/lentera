package commands

import (
	"context"
	"flag"
	"path/filepath"
	"slices"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/queue"

	"app/jobs"
	"app/practice"
	"app/services"
)

// PracticeImport loads the Exercism problem specifications into the
// practice bank (LEN-053). The problem text stays in MATERIALS_DIR and the
// database, never in the repo.
type PracticeImport struct {
	noVerify bool
}

func (*PracticeImport) Name() string { return "practice:import" }
func (*PracticeImport) Description() string {
	return "Import the Exercism problem specifications into the practice bank"
}

func (p *PracticeImport) Flags(flags *flag.FlagSet) {
	flags.BoolVar(&p.noVerify, "no-verify", false, "Do not queue the sandbox verification of the problems")
}

func (*PracticeImport) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "DIR", Description: "The problem-specifications folder (default: MATERIALS_DIR/problem-specifications)"},
	}
}

func (p *PracticeImport) Run(ctx context.Context, c *console.Console) error {
	dir := filepath.Join(services.From(ctx).MaterialsDir, "problem-specifications")
	if len(c.Args) > 0 {
		dir = c.Args[0]
	}
	drafts, report, err := practice.Import(dir)
	if err != nil {
		return err
	}
	ids, err := practice.Save(ctx, drafts)
	if err != nil {
		return err
	}

	reasons := map[string]int{}
	for _, why := range report.Skipped {
		reasons[shortReason(why)]++
	}
	c.Linef("%s: %d exercises, %d imported, %d skipped, %d error cases left out", dir,
		report.Problems, report.Imported, len(report.Skipped), report.DroppedCases)
	for _, lang := range practice.Languages {
		c.Linef("  %-10s %d imported, %d skipped", lang, report.PerLanguage[lang], len(report.SkippedLanguage[lang]))
	}
	keys := make([]string, 0, len(reasons))
	for k := range reasons {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		c.Linef("  skipped: %d %s", reasons[k], k)
	}
	for _, lang := range practice.Languages {
		for slug, why := range report.SkippedLanguage[lang] {
			c.Verbosef("  %s %s: %s", lang, slug, why)
		}
	}

	if p.noVerify {
		c.Line("The problems wait for verification. Run the command again without --no-verify.")
		return nil
	}
	for _, id := range ids {
		if _, err := queue.Dispatch(ctx, jobs.VerifyProblem{ProblemID: id}); err != nil {
			return err
		}
	}
	c.Successf("Queued %d sandbox verifications. Start the worker with queue:work.", len(ids))
	return nil
}

// shortReason groups reasons such as "integer 9223372036854775808 is too
// big" for the count.
func shortReason(why string) string {
	why = strings.TrimPrefix(why, "the canonical data shape is not supported: ")
	if strings.HasPrefix(why, "integer ") {
		return "integer is too big"
	}
	return why
}
