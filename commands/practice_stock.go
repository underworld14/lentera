package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"

	"go.laravel.com/console"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/practice"
	"app/services"
	"app/tutor"
)

// stockTries is the most generations per missing problem. Rejections are
// normal, but a model that fails all the time must not spend without end.
const stockTries = 3

// stockErrors is the number of errors in a row that stops the run.
const stockErrors = 3

// PracticeStock fills the offline problem stock (LEN-062): verified
// problems for each unlocked concept, so practice works without the LLM.
// It counts the stock first, so a second run only makes what is missing.
type PracticeStock struct {
	perConcept     int
	concepts, lang string
	user           string
	batch, yes     bool
}

func (*PracticeStock) Name() string { return "practice:stock" }
func (*PracticeStock) Description() string {
	return "Generate and verify practice problems until each unlocked concept has its stock"
}

func (p *PracticeStock) Flags(flags *flag.FlagSet) {
	flags.IntVar(&p.perConcept, "per-concept", 30, "The verified problems that each concept must have")
	flags.StringVar(&p.concepts, "concepts", "", "The concepts, separated by commas (default: all concepts that the user unlocked)")
	flags.StringVar(&p.user, "user", "", "The email of the user who pays the tokens and whose unlocked concepts count (default: the first admin)")
	flags.StringVar(&p.lang, "language", "go", "The language of the problems")
	flags.BoolVar(&p.batch, "batch", false, `Use the ":batch" variant of GENERATOR_MODEL`)
	flags.BoolVar(&p.yes, "yes", false, "Send the requests. Without it, the command only shows the plan.")
}

// stockRow is one line of the stock report.
type stockRow struct {
	concept                string
	before, made, rejected int
	rejects                map[string]int
}

func (p *PracticeStock) Run(ctx context.Context, c *console.Console) error {
	s := services.From(ctx)
	if p.perConcept < 1 {
		return errors.New("--per-concept must be 1 or more")
	}
	if !slices.Contains(practice.Languages, p.lang) {
		return fmt.Errorf("unknown language %q (use %s)", p.lang, strings.Join(practice.Languages, ", "))
	}
	owner, err := commandUser(ctx, p.user)
	if err != nil {
		return err
	}
	concepts := splitList(p.concepts)
	if len(concepts) == 0 {
		if concepts, err = unlockedConcepts(ctx, owner.ID); err != nil {
			return err
		}
	}
	if len(concepts) == 0 {
		return errors.New("no concept is unlocked: give --concepts")
	}
	stock, err := verifiedStock(ctx, p.lang)
	if err != nil {
		return err
	}

	llm, modelID := s.Generator, s.GeneratorLLM.Model
	if p.batch {
		cfg := s.GeneratorLLM
		if !strings.HasSuffix(cfg.Model, ":batch") {
			cfg.Model += ":batch"
		}
		llm, modelID = tutor.NewClient(cfg), cfg.Model
	}

	rows := make([]stockRow, len(concepts))
	need := 0
	for i, concept := range concepts {
		rows[i] = stockRow{concept: concept, before: stock[concept], rejects: map[string]int{}}
		need += max(0, p.perConcept-stock[concept])
	}
	c.Linef("Stock target: %d verified %s problems per concept, %d concepts, %d problems missing.", p.perConcept, p.lang, len(concepts), need)
	if need == 0 {
		printStock(c, rows)
		return nil
	}
	c.Linef("The run sends %d to %d generator requests to %s.", need, need*stockTries, modelID)
	if !p.yes {
		printStock(c, rows)
		c.Line("Nothing was sent. Run the command again with --yes to call the provider.")
		return nil
	}
	if !tutor.Ready(llm) {
		return errors.New("the generator is not set up: set LLM_API_KEY and GENERATOR_MODEL or LLM_MODEL")
	}

	offline, spent, failed := false, false, 0
	for i := range rows {
		row := &rows[i]
		missing := p.perConcept - row.before
		for try := 0; row.made < missing && try < missing*stockTries && !offline && !spent; try++ {
			gen, err := stockOne(ctx, llm, s, owner.ID, row.concept, p.lang)
			if err != nil {
				failed++
				if failed == stockErrors {
					printStock(c, rows)
					return fmt.Errorf("%d errors in a row, the last: %w", failed, err)
				}
			} else {
				failed = 0
			}
			switch {
			case gen.Status == models.GenerationReady:
				row.made++
			case gen.RejectCode == practice.RejectOffline:
				offline = true
			case gen.RejectCode == practice.RejectBudget:
				spent = true
			default:
				row.rejected++
				row.rejects[gen.RejectCode]++
			}
			c.Verbosef("  %s: %s %s", row.concept, gen.Status, gen.Reason)
		}
	}
	printStock(c, rows)
	if offline {
		c.Line("The generator is offline. The stock above is what practice can use. Run the command again later.")
	}
	if spent {
		c.Line("The monthly token budget is used up. The stock above is what practice can use. Run the command again next month.")
	}
	return nil
}

// stockOne makes one generation row and runs it as the job does. An error
// that is not a rejection, such as a provider error or a stopped sandbox,
// rejects the row with llm_error, as the job does after its last try, and
// returns.
func stockOne(ctx context.Context, llm tutor.Tutor, s *services.Services, userID int64, concept, lang string) (models.PracticeGeneration, error) {
	now := date.Now(ctx)
	g := models.PracticeGeneration{
		UserID: userID, Concept: concept, Language: lang,
		Mix:       db.NewJSON(practice.RandomMix(concept, rand.IntN)),
		Status:    models.GenerationGenerating,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := model.Create(ctx, &g); err != nil {
		return g, err
	}
	gen, err := practice.Produce(ctx, llm, s.Sandbox, g.ID)
	if err == nil {
		return gen, nil
	}
	r := &practice.Rejection{Code: practice.RejectLLMError, Reason: "the generator stopped with an error: " + err.Error()}
	if rerr := practice.Reject(ctx, &gen, r); rerr != nil {
		return gen, rerr
	}
	return gen, err
}

// unlockedConcepts gives the concepts of the bank and of the unlock file
// that the user unlocked.
func unlockedConcepts(ctx context.Context, userID int64) ([]string, error) {
	all, err := practice.Concepts(ctx)
	if err != nil {
		return nil, err
	}
	need, err := practice.ConceptLessons(services.From(ctx).PracticeConcepts)
	if err != nil {
		return nil, err
	}
	for _, c := range slices.Sorted(maps.Keys(need)) {
		if !slices.Contains(all, c) {
			all = append(all, c)
		}
	}
	locked, err := practice.Locked(ctx, userID)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(c string) bool { return len(locked[c]) > 0 })
	slices.Sort(all)
	return all, nil
}

// verifiedStock counts the verified problems of each concept that
// practice.Next can pick in the language. A flagged problem is not in it.
func verifiedStock(ctx context.Context, lang string) (map[string]int, error) {
	problems, err := model.Query[models.PracticeProblem]().
		WhereEq("status", models.ProblemVerified).
		WhereNull("flagged_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	stock := map[string]int{}
	for _, p := range problems {
		if !p.Verified(lang) {
			continue
		}
		for _, c := range p.Concepts.V {
			stock[c]++
		}
	}
	return stock, nil
}

func printStock(c *console.Console, rows []stockRow) {
	c.Line("| Concept | Before | Made now | Rejected now | Verified now | Rejects |")
	c.Line("|---|---|---|---|---|---|")
	for _, r := range rows {
		rejects := make([]string, 0, len(r.rejects))
		for _, code := range slices.Sorted(maps.Keys(r.rejects)) {
			rejects = append(rejects, fmt.Sprintf("%s %d", code, r.rejects[code]))
		}
		if len(rejects) == 0 {
			rejects = append(rejects, "none")
		}
		c.Linef("| %s | %d | %d | %d | %d | %s |", r.concept, r.before, r.made, r.rejected, r.before+r.made, strings.Join(rejects, ", "))
	}
}
