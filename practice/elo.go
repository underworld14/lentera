package practice

import (
	"math"

	"app/models"
)

// Elo constants. A user concept rating moves faster than a problem rating,
// because one user makes the attempts and a problem gets fewer of them.
const (
	TargetSuccess = 0.70
	UserK         = 32.0
	ProblemK      = 16.0
)

// Expected is the chance that a user with the rating user passes a problem
// with the rating problem.
func Expected(user, problem float64) float64 {
	return 1 / (1 + math.Pow(10, (problem-user)/400))
}

// UpdateElo gives the rating changes of one rated attempt. The user gains
// what the problem loses, scaled by the two K values.
func UpdateElo(user, problem float64, passed bool) (userChange, problemChange float64) {
	score := 0.0
	if passed {
		score = 1
	}
	surprise := score - Expected(user, problem)
	return UserK * surprise, -ProblemK * surprise
}

// UserRating is the rating of a user for a problem: the mean of the user
// ratings of its concepts. A concept with no rating has the start rating.
func UserRating(ratings map[string]float64, concepts []string) float64 {
	if len(concepts) == 0 {
		return models.StartRating
	}
	sum := 0.0
	for _, c := range concepts {
		sum += startRating(ratings, c)
	}
	return sum / float64(len(concepts))
}
