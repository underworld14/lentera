package practice

import (
	"context"
	"slices"

	"go.laravel.com/model"

	"app/models"
)

// Ratings gives the Elo rating of the user in each concept that has one.
func Ratings(ctx context.Context, userID int64) (map[string]float64, error) {
	rows, err := model.Query[models.PracticeRating]().WhereEq("user_id", userID).Get(ctx)
	if err != nil {
		return nil, err
	}
	m := make(map[string]float64, len(rows))
	for _, r := range rows {
		m[r.Concept] = r.Rating
	}
	return m, nil
}

func startRating(ratings map[string]float64, concept string) float64 {
	if r, ok := ratings[concept]; ok {
		return r
	}
	return models.StartRating
}

// Concepts lists the concepts of the verified problems, sorted.
func Concepts(ctx context.Context) ([]string, error) {
	problems, err := model.Query[models.PracticeProblem]().WhereEq("status", models.ProblemVerified).Get(ctx)
	if err != nil {
		return nil, err
	}
	var all []string
	for _, p := range problems {
		for _, c := range p.Concepts.V {
			if !slices.Contains(all, c) {
				all = append(all, c)
			}
		}
	}
	slices.Sort(all)
	return all, nil
}
