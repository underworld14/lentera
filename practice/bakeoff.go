package practice

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"app/models"
	"app/runner"
	"app/tutor"
)

// Cost sources of a bake-off trial.
const (
	CostFromProvider = "provider"
	CostFromPrices   = "price table"
	CostMixed        = "provider + price table"
	CostUnknown      = "unknown"
)

// Candidate is one model of the bake-off (LEN-034). Name is the name in
// the ticket. Model is the provider model id that the owner mapped to the
// name. LLM asks that model.
type Candidate struct {
	Name  string
	Model string
	LLM   tutor.Config
	// Price is the price in US dollars of one million prompt and
	// completion tokens. It gives the cost of a reply without a provider
	// cost. It is nil when the owner gave no price.
	Price *Price
}

// Price is the price in US dollars of one million tokens.
type Price struct{ Prompt, Completion float64 }

// Trial is the bake-off result of one candidate.
type Trial struct {
	Candidate string
	Model     string
	Requests  int
	Verified  int
	// Cost is the cost in US dollars of all the requests.
	Cost float64
	// fromProvider, fromPrices and noCost count the requests by the source
	// of their cost.
	fromProvider, fromPrices, noCost int
	Latencies                        []time.Duration
	Rejects                          map[string]int
}

// PassRate is the share of the requests that gave a verified problem.
func (t Trial) PassRate() float64 {
	if t.Requests == 0 {
		return 0
	}
	return float64(t.Verified) / float64(t.Requests)
}

// CostSource tells where the cost comes from.
func (t Trial) CostSource() string {
	switch {
	case t.noCost > 0 || t.Requests == 0:
		return CostUnknown
	case t.fromPrices == 0:
		return CostFromProvider
	case t.fromProvider == 0:
		return CostFromPrices
	}
	return CostMixed
}

// CostPerVerified is the cost of all the requests divided by the verified
// problems. It is false when the cost is unknown or no problem passed.
func (t Trial) CostPerVerified() (float64, bool) {
	if t.CostSource() == CostUnknown || t.Verified == 0 {
		return 0, false
	}
	return t.Cost / float64(t.Verified), true
}

// MedianLatency is the median time of the LLM replies.
func (t Trial) MedianLatency() time.Duration {
	if len(t.Latencies) == 0 {
		return 0
	}
	l := slices.Clone(t.Latencies)
	slices.Sort(l)
	if n := len(l); n%2 == 0 {
		return (l[n/2-1] + l[n/2]) / 2
	}
	return l[len(l)/2]
}

// TryCandidate asks the candidate for one problem per mix and checks each
// problem in the sandbox with the same steps as Produce: AskGenerator, then
// CheckGenerated. It does not save the problems and does not compare them
// with the bank, because the bank is not a property of the model. An LLM
// error counts as a rejection. An offline provider and a sandbox error stop
// the trial.
func TryCandidate(ctx context.Context, c Candidate, sb runner.Sandbox, mixes []models.GenerationMix, language string) (Trial, error) {
	t := Trial{Candidate: c.Name, Model: c.Model, Rejects: map[string]int{}}
	for _, mix := range mixes {
		start := time.Now()
		g, usage, err := AskGenerator(ctx, c.LLM, mix, language, true)
		t.Requests++
		t.Latencies = append(t.Latencies, time.Since(start))
		t.addCost(usage, c.Price)

		r, rejected := errors.AsType[*Rejection](err)
		switch {
		case rejected && r.Code == RejectOffline:
			return t, fmt.Errorf("%s (%s): %w", c.Name, c.Model, r)
		case rejected:
			t.Rejects[r.Code]++
			continue
		case err != nil:
			t.Rejects[RejectLLMError]++
			continue
		}

		_, err = CheckGenerated(ctx, sb, g)
		if r, ok := errors.AsType[*Rejection](err); ok {
			t.Rejects[r.Code]++
			continue
		}
		if err != nil {
			return t, err
		}
		t.Verified++
	}
	return t, nil
}

func (t *Trial) addCost(u tutor.Usage, p *Price) {
	switch {
	case u.Cost > 0:
		t.Cost += u.Cost
		t.fromProvider++
	case p != nil && u.Total() > 0:
		t.Cost += (float64(u.PromptTokens)*p.Prompt + float64(u.CompletionTokens)*p.Completion) / 1e6
		t.fromPrices++
	default:
		t.noCost++
	}
}

// BakeOffTable writes the trials as a Markdown table.
func BakeOffTable(trials []Trial) string {
	var b strings.Builder
	b.WriteString("| Candidate | Provider model | Verified | Pass rate | Cost per verified problem | Median latency | Cost source | Rejects |\n")
	b.WriteString("|---|---|---|---|---|---|---|---|\n")
	for _, t := range trials {
		cost := "n/a"
		if c, ok := t.CostPerVerified(); ok {
			cost = fmt.Sprintf("$%.5f", c)
		}
		fmt.Fprintf(&b, "| %s | %s | %d/%d | %.0f%% | %s | %.1f s | %s | %s |\n",
			t.Candidate, t.Model, t.Verified, t.Requests, t.PassRate()*100, cost,
			t.MedianLatency().Seconds(), t.CostSource(), rejectList(t.Rejects))
	}
	return b.String()
}

func rejectList(rejects map[string]int) string {
	codes := make([]string, 0, len(rejects))
	for code := range rejects {
		codes = append(codes, code)
	}
	if len(codes) == 0 {
		return "none"
	}
	slices.Sort(codes)
	parts := make([]string, len(codes))
	for i, code := range codes {
		parts[i] = fmt.Sprintf("%s %d", code, rejects[code])
	}
	return strings.Join(parts, ", ")
}
