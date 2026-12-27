package practice

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
	"app/runner"
)

// Save writes imported drafts to the bank. A problem that is already in the
// bank gets the new text and tests, and its languages wait for a new
// verification. Its rating stays, because the Elo updates changed it.
// The case keys go with each problem, so the generator can find
// generated problems that overlap a bank problem.
func Save(ctx context.Context, drafts []Draft) ([]int64, error) {
	now := date.Now(ctx)
	rows := make([]db.Values, len(drafts))
	for i, d := range drafts {
		langs := map[string]models.ProblemLanguage{}
		for lang, ch := range d.Challenges {
			langs[lang] = models.ProblemLanguage{Challenge: ch, Signature: d.Signatures[lang], Status: models.LanguagePending}
		}
		rows[i] = db.Values{
			"slug": d.Slug, "title": d.Title, "statement": d.Statement,
			"concepts":   db.NewJSON(d.Concepts),
			"rating":     d.Rating,
			"languages":  db.NewJSON(langs),
			"status":     models.ProblemImported,
			"source":     ExercismSource + "/exercises/" + d.Slug,
			"license":    ExercismLicense,
			"cases":      db.NewJSON(CaseKeys(d.Spec)),
			"created_at": now, "updated_at": now,
		}
	}
	if len(rows) == 0 {
		return nil, nil
	}
	if _, err := db.Table("practice_problems").Upsert(ctx, rows, []string{"slug"},
		[]string{"title", "statement", "concepts", "languages", "status", "source", "license", "cases", "updated_at"},
	); err != nil {
		return nil, err
	}
	slugs := make([]string, len(drafts))
	for i, d := range drafts {
		slugs[i] = d.Slug
	}
	return model.Query[models.PracticeProblem]().WhereIn("slug", slugs).OrderBy("id").Pluck[int64](ctx, "id")
}

// VerifyProblem checks each pending language of one problem in the sandbox
// and saves the result. The problem is verified when one language passes the
// check, and rejected when none does.
func VerifyProblem(ctx context.Context, sb runner.Sandbox, id int64) (models.PracticeProblem, error) {
	p, err := model.Find[models.PracticeProblem](ctx, id)
	if err != nil {
		return p, err
	}
	langs := p.Languages.V
	for lang, l := range langs {
		if l.Status != models.LanguagePending {
			continue
		}
		ok, why, err := Verify(ctx, sb, l.Challenge)
		if err != nil {
			return p, err
		}
		l.Status, l.Reason = models.LanguageVerified, ""
		if !ok {
			l.Status, l.Reason = models.LanguageRejected, why
		}
		langs[lang] = l
	}
	p.Status = models.ProblemRejected
	for _, l := range langs {
		if l.Status == models.LanguageVerified {
			p.Status = models.ProblemVerified
		}
	}
	_, err = db.Table("practice_problems").WhereEq("id", id).Update(ctx, db.Values{
		"languages": db.NewJSON(langs), "status": p.Status, "updated_at": date.Now(ctx),
	})
	return p, err
}
