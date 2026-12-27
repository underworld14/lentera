package practice

import (
	"context"
	"errors"
	"log/slog"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/runner"
	"app/services"
	"app/tutor"
)

// GeneratorMaxTokens is the token limit of one generator reply.
// At medium effort a reply used up to 3931 tokens (LEN-097).
const GeneratorMaxTokens = 6000

// Produce runs one generation: it asks the LLM for a problem (once more when
// the reply is not usable JSON), removes
// duplicates and overlapping problems, checks the reference and the mutants
// in the sandbox and saves the problem. A rejected generation keeps its
// reject code and reason. Other errors return, so the job can try again.
func Produce(ctx context.Context, llm tutor.Tutor, sb runner.Sandbox, id int64) (models.PracticeGeneration, error) {
	gen, err := model.Find[models.PracticeGeneration](ctx, id)
	if err != nil || gen.Final() {
		return gen, err
	}
	// A student who left after the job was queued must not cost tokens.
	student, err := model.Find[models.User](ctx, gen.UserID)
	if err != nil {
		return gen, err
	}
	if student.Disabled() {
		return gen, Reject(ctx, &gen, reject(RejectDisabled, "the account is disabled"))
	}
	if gen.Status != models.GenerationGenerating {
		if err := setGeneration(ctx, &gen, db.Values{"status": models.GenerationGenerating}); err != nil {
			return gen, err
		}
	}

	if err := checkBudget(ctx, gen.UserID); err != nil {
		if r, ok := errors.AsType[*Rejection](err); ok {
			return gen, Reject(ctx, &gen, r)
		}
		return gen, err
	}

	g, usage, err := AskGenerator(ctx, llm, gen.Mix.V, gen.Language, false)
	// A reply that is not a usable problem gets one more try. Both calls cost tokens.
	if r, ok := errors.AsType[*Rejection](err); ok && r.Code == RejectBadJSON {
		again, retryUsage, retryErr := AskGenerator(ctx, llm, gen.Mix.V, gen.Language, false)
		g, err, usage = again, retryErr, usage.Plus(retryUsage)
	}
	if usage.Total() > 0 {
		if err := models.AddTutorUsage(ctx, gen.UserID, usage.PromptTokens, usage.CompletionTokens); err != nil {
			return gen, err
		}
	}
	if err == nil {
		err = checkNew(ctx, g)
	}
	if r, ok := errors.AsType[*Rejection](err); ok {
		return gen, Reject(ctx, &gen, r)
	}
	if err != nil {
		return gen, err
	}

	if err := setGeneration(ctx, &gen, db.Values{"status": models.GenerationVerifying}); err != nil {
		return gen, err
	}
	checked, err := CheckGenerated(ctx, sb, g)
	if r, ok := errors.AsType[*Rejection](err); ok {
		return gen, Reject(ctx, &gen, r)
	}
	if err != nil {
		return gen, err
	}

	ratings, err := Ratings(ctx, gen.UserID)
	if err != nil {
		return gen, err
	}
	g.Concepts = []string{gen.Concept}
	g.Rating = TargetRating(startRating(ratings, gen.Concept))
	problemID, err := saveGenerated(ctx, g, checked.ReviewAI)
	if err != nil {
		return gen, err
	}
	slog.InfoContext(ctx, "practice: generated a problem", "generation", gen.ID, "problem", problemID,
		"killed", checked.Killed, "survived", checked.Survived, "invalid", checked.Invalid)
	return gen, setGeneration(ctx, &gen, db.Values{"status": models.GenerationReady, "problem_id": problemID})
}

// checkBudget gives a *Rejection with RejectBudget when the user used the
// monthly token cap.
func checkBudget(ctx context.Context, userID int64) error {
	used, err := models.TutorTokensThisMonth(ctx, userID)
	if err != nil {
		return err
	}
	if used >= services.From(ctx).TutorLimits.MonthlyTokens {
		return reject(RejectBudget, "the token budget for this month is used up")
	}
	return nil
}

// AskGenerator asks the LLM for one problem of the mix and parses the reply. The
// request uses the JSON mode, so OpenRouter sends provider.require_parameters.
// cost asks OpenRouter for the cost of the answer. An offline provider and a
// reply that is not a problem give a *Rejection. Other LLM errors return as
// they are.
func AskGenerator(ctx context.Context, llm tutor.Tutor, mix models.GenerationMix, language string, cost bool) (Generated, tutor.Usage, error) {
	reply, usage, err := tutor.Complete(ctx, llm, tutor.Request{
		System:    GeneratorSystem,
		Messages:  []tutor.Message{{Role: tutor.RoleUser, Content: GeneratorPrompt(mix, language)}},
		MaxTokens: GeneratorMaxTokens,
		// A problem with its tests and solution is the hardest task here.
		Effort: "medium",
		JSON:   true,
		Cost:   cost,
	})
	switch {
	case errors.Is(err, tutor.ErrOffline), errors.Is(err, tutor.ErrNotConfigured):
		return Generated{}, usage, reject(RejectOffline, "the problem generator is offline")
	case err != nil:
		return Generated{}, usage, err
	}
	g, err := ParseGenerated(reply, language)
	return g, usage, err
}

// checkNew rejects a problem whose cases are the same as the cases of a
// bank problem (a duplicate), or overlap them above OverlapLimit.
func checkNew(ctx context.Context, g Generated) error {
	problems, err := model.Query[models.PracticeProblem]().Get(ctx)
	if err != nil {
		return err
	}
	for _, p := range problems {
		if (p.Hash != nil && *p.Hash == g.Hash) || (len(p.Cases.V) > 0 && HashKeys(p.Cases.V) == g.Hash) {
			return reject(RejectDuplicate, "the tests are the same as the tests of %q", p.Title)
		}
	}
	for _, p := range problems {
		if share := Overlap(g.Cases, p.Cases.V); share > OverlapLimit {
			return reject(RejectOverlap, "%.0f%% of the tests are also tests of %q (the limit is %.0f%%)",
				share*100, p.Title, OverlapLimit*100)
		}
	}
	return nil
}

func saveGenerated(ctx context.Context, g Generated, review *models.ReviewAI) (int64, error) {
	now := date.Now(ctx)
	langs := map[string]models.ProblemLanguage{
		g.Language: {Challenge: g.Challenge(), Signature: g.Signatures[g.Language], Status: models.LanguageVerified},
	}
	p := models.PracticeProblem{
		Slug: g.Slug, Title: g.Title, Statement: g.Statement,
		Concepts:  db.NewJSON(g.Concepts),
		Rating:    g.Rating,
		Languages: db.NewJSON(langs),
		Status:    models.ProblemVerified,
		Source:    models.GeneratedSource,
		Hash:      &g.Hash,
		Cases:     db.NewJSON(g.Cases),
		CreatedAt: now, UpdatedAt: now,
	}
	if review != nil {
		r := db.NewJSON(*review)
		p.ReviewAI = &r
	}
	err := model.Create(ctx, &p)
	return p.ID, err
}

// Reject ends a generation with the code and the reason of r, and logs it.
func Reject(ctx context.Context, gen *models.PracticeGeneration, r *Rejection) error {
	slog.WarnContext(ctx, "practice: generation rejected", "generation", gen.ID, "code", r.Code, "reason", r.Reason)
	return setGeneration(ctx, gen, db.Values{
		"status": models.GenerationRejected, "reject_code": r.Code, "reason": r.Reason,
	})
}

func setGeneration(ctx context.Context, gen *models.PracticeGeneration, values db.Values) error {
	values["updated_at"] = date.Now(ctx)
	if _, err := db.Table("practice_generations").WhereEq("id", gen.ID).Update(ctx, values); err != nil {
		return err
	}
	if s, ok := values["status"].(string); ok {
		gen.Status = s
	}
	if c, ok := values["reject_code"].(string); ok {
		gen.RejectCode = c
	}
	if r, ok := values["reason"].(string); ok {
		gen.Reason = r
	}
	if id, ok := values["problem_id"].(int64); ok {
		gen.ProblemID = &id
	}
	return nil
}

// RejectCounts counts the rejected generations of one user for each
// reject code.
func RejectCounts(ctx context.Context, userID int64) (map[string]int, error) {
	codes, err := model.Query[models.PracticeGeneration]().
		WhereEq("user_id", userID).
		WhereEq("status", models.GenerationRejected).
		Pluck[string](ctx, "reject_code")
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, c := range codes {
		counts[c]++
	}
	return counts, nil
}
