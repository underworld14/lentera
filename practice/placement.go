package practice

import (
	"context"
	"slices"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// PlacementSize is the number of problems in the placement.
const PlacementSize = 5

// placementK is larger than UserK, so five problems move the start
// ratings far enough.
const placementK = 4 * UserK

// PlacementProblems gives PlacementSize verified problems in the language,
// spread from the easiest to the hardest, easiest first. Locked concepts
// are in it too, because the placement tests what the user knows already.
func PlacementProblems(ctx context.Context, language string) ([]models.PracticeProblem, error) {
	all, err := model.Query[models.PracticeProblem]().
		WhereEq("status", models.ProblemVerified).
		OrderBy("rating").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(p models.PracticeProblem) bool { return !p.Verified(language) })
	if len(all) <= PlacementSize {
		return all, nil
	}
	picked := make([]models.PracticeProblem, PlacementSize)
	for i := range picked {
		picked[i] = all[i*(len(all)-1)/(PlacementSize-1)]
	}
	return picked, nil
}

// PlacementResult is the result of one placement problem.
type PlacementResult struct {
	ProblemID int64
	Passed    bool
}

// Place sets the first concept ratings of the user from the placement
// results, in order, with the larger placementK. The problem ratings and
// the review queue do not change, because a placement is not an attempt.
func Place(ctx context.Context, userID int64, results []PlacementResult) error {
	if len(results) == 0 {
		return nil
	}
	ratings, err := Ratings(ctx, userID)
	if err != nil {
		return err
	}
	changed := map[string]bool{}
	for _, res := range results {
		problem, err := model.Find[models.PracticeProblem](ctx, res.ProblemID)
		if err != nil {
			return err
		}
		concepts := problem.Concepts.V
		if len(concepts) == 0 {
			concepts = DefaultInfo.Concepts
		}
		score := 0.0
		if res.Passed {
			score = 1
		}
		change := placementK * (score - Expected(UserRating(ratings, concepts), problem.Rating))
		for _, c := range concepts {
			ratings[c] = startRating(ratings, c) + change
			changed[c] = true
		}
	}

	now := date.Now(ctx)
	rows := make([]db.Values, 0, len(changed))
	for c := range changed {
		rows = append(rows, db.Values{
			"user_id": userID, "concept": c, "rating": ratings[c], "attempts": 0,
			"created_at": now, "updated_at": now,
		})
	}
	_, err = db.Table("practice_ratings").Upsert(ctx, rows, []string{"user_id", "concept"}, []string{"rating", "updated_at"})
	return err
}
