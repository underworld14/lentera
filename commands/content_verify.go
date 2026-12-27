package commands

import (
	"context"
	"flag"
	"fmt"

	"go.laravel.com/console"

	"app/runner"
	"app/services"
)

// ContentVerify runs every reference solution in the sandbox (LEN-065). A
// failed reference means the run spec in CONTENT_DIR does not work in the
// sandbox, so a learner could never pass that lesson.
type ContentVerify struct {
	course   string
	output   bool
	starters bool
}

func (*ContentVerify) Name() string { return "content:verify" }
func (*ContentVerify) Description() string {
	return "Run every reference solution in the sandbox and report the failures"
}

func (v *ContentVerify) Flags(flags *flag.FlagSet) {
	flags.StringVar(&v.course, "course", "", "Verify only this course slug")
	flags.BoolVar(&v.output, "output", false, "Show the full run output of each failure")
	flags.BoolVar(&v.starters, "starters", false, "Run the starter code instead; a starter that passes shows a weak test")
}

func (v *ContentVerify) Run(ctx context.Context, c *console.Console) error {
	svc := services.From(ctx)
	slugs := []string{v.course}
	if v.course == "" {
		cat, err := svc.Content.Catalog()
		if err != nil {
			return err
		}
		slugs = slugs[:0]
		for _, cs := range cat.Courses {
			slugs = append(slugs, cs.Slug)
		}
	}
	if v.starters {
		return v.runStarters(ctx, c, svc, slugs)
	}
	passed, failed := 0, 0
	for _, slug := range slugs {
		p, f := 0, 0
		err := runner.VerifyCourse(ctx, svc.Sandbox, svc.Content, slug, func(r runner.Reference) {
			if r.Pass() {
				p++
				return
			}
			f++
			c.Line(fmt.Sprintf("FAIL %s/%s %s: %s", r.Course, r.Lesson, r.Verdict.Outcome, r.LastLine()))
			if v.output {
				c.Line(r.Verdict.Output)
			}
		})
		if err != nil {
			return err
		}
		if p+f > 0 {
			c.Line(fmt.Sprintf("%s: %d passed, %d failed", slug, p, f))
		}
		passed, failed = passed+p, failed+f
	}
	c.Line(fmt.Sprintf("%d references passed, %d failed", passed, failed))
	if failed > 0 {
		return fmt.Errorf("%d reference solutions failed in the sandbox", failed)
	}
	return nil
}

func (v *ContentVerify) runStarters(ctx context.Context, c *console.Console, svc *services.Services, slugs []string) error {
	weak := 0
	for _, slug := range slugs {
		err := runner.VerifyStarters(ctx, svc.Sandbox, svc.Content, slug, func(r runner.Reference) {
			if r.Pass() {
				weak++
				c.Line(fmt.Sprintf("WEAK %s/%s: the starter passes", r.Course, r.Lesson))
			}
		})
		if err != nil {
			return err
		}
	}
	c.Line(fmt.Sprintf("%d starters pass", weak))
	if weak > 0 {
		return fmt.Errorf("%d starters pass their own check", weak)
	}
	return nil
}
