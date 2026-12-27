package commands

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/date"

	"app/models"
	"app/practice"
	"app/services"
	"app/tutor"
)

// BakeOffModels are the candidate names of LEN-034. The owner maps each
// name to a provider model id with --map or BAKEOFF_MODEL_MAP.
const BakeOffModels = "qwen4-35b-a3b,deepseek-v4.1-flash,claude-haiku-5.5,gpt-6-luna"

// PracticeBakeOff compares generator models (LEN-034). Each model writes
// the same problems, and the sandbox checks them as for a real generation.
type PracticeBakeOff struct {
	models, concepts, language, mapping, prices, out string
	count                                            int
	yes                                              bool
}

func (*PracticeBakeOff) Name() string { return "practice:bakeoff" }
func (*PracticeBakeOff) Description() string {
	return "Compare generator models: verified share, cost per verified problem, median latency"
}

func (b *PracticeBakeOff) Flags(flags *flag.FlagSet) {
	flags.StringVar(&b.models, "models", BakeOffModels, "The candidate names, separated by commas")
	flags.IntVar(&b.count, "count", 20, "The problems per candidate")
	flags.StringVar(&b.concepts, "concepts", "", "The concepts, separated by commas (default: the concepts of the bank)")
	flags.StringVar(&b.language, "language", "go", "The language of the problems")
	flags.StringVar(&b.mapping, "map", "", `Provider model ids as "name=provider/id,..." (adds to BAKEOFF_MODEL_MAP; a name without an id is the id)`)
	flags.StringVar(&b.prices, "prices", "", `USD per million prompt/completion tokens as "name=0.1/0.4,..." (adds to BAKEOFF_PRICES; used when the provider sends no cost)`)
	flags.StringVar(&b.out, "out", "", "The Markdown file of the results (default: storage/app/private/bakeoff/<time>.md)")
	flags.BoolVar(&b.yes, "yes", false, "Send the requests. Without it, the command only shows the plan.")
}

func (b *PracticeBakeOff) Run(ctx context.Context, c *console.Console) error {
	s := services.From(ctx)
	names := splitList(b.models)
	if len(names) == 0 || b.count < 1 {
		return errors.New("give at least one model and a count of 1 or more")
	}
	if !slices.Contains(practice.Languages, b.language) {
		return fmt.Errorf("unknown language %q (use %s)", b.language, strings.Join(practice.Languages, ", "))
	}
	mapping, err := pairs(s.BakeOffModels + "," + b.mapping)
	if err != nil {
		return fmt.Errorf("model map: %w", err)
	}
	prices, err := priceTable(s.BakeOffPrices + "," + b.prices)
	if err != nil {
		return fmt.Errorf("prices: %w", err)
	}
	concepts := splitList(b.concepts)
	if len(concepts) == 0 {
		if concepts, err = practice.Concepts(ctx); err != nil {
			return err
		}
	}
	if len(concepts) == 0 {
		return errors.New("the bank has no concepts: give --concepts")
	}

	candidates := make([]practice.Candidate, len(names))
	c.Linef("The bake-off sends %d requests: %d models x %d %s problems (%s).",
		len(names)*b.count, len(names), b.count, b.language, strings.Join(concepts, ", "))
	for i, name := range names {
		id := mapping[name]
		if id == "" {
			id = name
		}
		candidates[i] = practice.Candidate{Name: name, Model: id}
		if p, ok := prices[name]; ok {
			candidates[i].Price = &p
		}
		price := "provider cost only"
		if p := candidates[i].Price; p != nil {
			price = fmt.Sprintf("provider cost, else $%g/$%g per million tokens", p.Prompt, p.Completion)
		}
		c.Linef("  %s -> %s (%s)", name, id, price)
	}
	if !b.yes {
		c.Line("Nothing was sent. Run the command again with --yes to call the provider.")
		return nil
	}
	if s.GeneratorLLM.APIKey == "" {
		return errors.New("LLM_API_KEY is not set")
	}

	rng := rand.New(rand.NewPCG(34, 34))
	mixes := make([]models.GenerationMix, b.count)
	for i := range mixes {
		mixes[i] = practice.RandomMix(concepts[i%len(concepts)], rng.IntN)
	}
	trials := make([]practice.Trial, 0, len(candidates))
	for _, cand := range candidates {
		cfg := s.GeneratorLLM
		cfg.Model = cand.Model
		cand.LLM = tutor.NewClient(cfg)
		c.Linef("Asking %s for %d problems ...", cand.Name, b.count)
		trial, err := practice.TryCandidate(ctx, cand, s.Sandbox, mixes, b.language)
		if err != nil {
			return err
		}
		trials = append(trials, trial)
	}

	now := date.Now(ctx)
	report := fmt.Sprintf("# Generator bake-off, %s\n\n%d %s problems per model, concepts: %s.\n\n%s",
		now.Format("2006-01-02 15:04"), b.count, b.language, strings.Join(concepts, ", "), practice.BakeOffTable(trials))
	path := b.out
	if path == "" {
		path = config.From(ctx).App.StoragePath("app", "private", "bakeoff", now.Format("20060102-150405")+".md")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(report), 0o644); err != nil {
		return err
	}
	c.Line(report)
	c.Linef("Wrote %s", path)
	return nil
}

func splitList(s string) []string {
	var out []string
	for part := range strings.SplitSeq(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// pairs reads "a=x,b=y". A later pair wins, so the flag can follow the env.
func pairs(s string) (map[string]string, error) {
	m := map[string]string{}
	for _, part := range splitList(s) {
		k, v, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(k) == "" || strings.TrimSpace(v) == "" {
			return nil, fmt.Errorf("%q is not name=value", part)
		}
		m[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return m, nil
}

// priceTable reads "name=prompt/completion,...".
func priceTable(s string) (map[string]practice.Price, error) {
	raw, err := pairs(s)
	if err != nil {
		return nil, err
	}
	prices := map[string]practice.Price{}
	for name, v := range raw {
		in, out, ok := strings.Cut(v, "/")
		prompt, err1 := strconv.ParseFloat(in, 64)
		completion, err2 := strconv.ParseFloat(out, 64)
		if !ok || err1 != nil || err2 != nil {
			return nil, fmt.Errorf("%s=%s is not prompt/completion", name, v)
		}
		prices[name] = practice.Price{Prompt: prompt, Completion: completion}
	}
	return prices, nil
}
