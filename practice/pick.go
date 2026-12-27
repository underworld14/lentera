package practice

import (
	"cmp"
	"context"
	"math"
	"slices"

	"go.laravel.com/model"

	"app/models"
)

// Pick is the next practice problem for a user.
type Pick struct {
	Problem  models.PracticeProblem
	Language string
	// UserRating is the user rating for the problem, the mean of the
	// concept ratings. Expected is the chance of a pass.
	UserRating float64
	Expected   float64
}

// Next picks a new problem for the user in the language: a verified
// problem that the user did not try yet and did not flag, with all its
// concepts unlocked.
// It picks the problem whose expected success is nearest TargetSuccess,
// and on a tie the lowest id. Problems that the user tried come back
// through the review queue. ok is false when no problem fits.
func Next(ctx context.Context, userID int64, language string) (pick Pick, ok bool, err error) {
	picks, err := NextN(ctx, userID, language, 1)
	if err != nil || len(picks) == 0 {
		return pick, false, err
	}
	return picks[0], true, nil
}

// NextN gives up to n new problems in the order that Next picks them: the
// nearest expected success to TargetSuccess first, then the lowest id.
func NextN(ctx context.Context, userID int64, language string, n int) ([]Pick, error) {
	flagged, err := flaggedBy(ctx, userID)
	if err != nil {
		return nil, err
	}
	problems, err := model.Query[models.PracticeProblem]().
		WhereEq("status", models.ProblemVerified).
		WhereNull("flagged_at").
		WhereNotIn("id", flagged).
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	tried, err := model.Query[models.PracticeAttempt]().
		WhereEq("user_id", userID).
		Distinct().
		Pluck[int64](ctx, "problem_id")
	if err != nil {
		return nil, err
	}
	seen := make(map[int64]bool, len(tried))
	for _, id := range tried {
		seen[id] = true
	}
	locked, err := Locked(ctx, userID)
	if err != nil {
		return nil, err
	}
	ratings, err := Ratings(ctx, userID)
	if err != nil {
		return nil, err
	}

	var picks []Pick
	for _, p := range problems {
		if seen[p.ID] || !p.Verified(language) || !unlocked(locked, p.Concepts.V) {
			continue
		}
		user := UserRating(ratings, p.Concepts.V)
		picks = append(picks, Pick{Problem: p, Language: language, UserRating: user, Expected: Expected(user, p.Rating)})
	}
	// The problems come sorted by id, so a stable sort keeps the lowest id
	// first on a tie.
	slices.SortStableFunc(picks, func(a, b Pick) int {
		return cmp.Compare(math.Abs(a.Expected-TargetSuccess), math.Abs(b.Expected-TargetSuccess))
	})
	return picks[:min(n, len(picks))], nil
}
