package practice

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/model"

	"app/models"
)

// QueueSize is the number of problems in the practice queue of one study
// day: the due reviews first, then new problems.
const QueueSize = 5

// Queue is the practice queue of a user for the study day.
type Queue struct {
	Size int
	// Done counts the problems that the user rated in the study day. Items
	// holds the problems that are left, at most Size minus Done.
	Done  int
	Items []QueueItem
}

// QueueItem is one problem in the queue. Review tells a due review from a
// new problem.
type QueueItem struct {
	Problem  models.PracticeProblem
	Review   bool
	Expected float64
}

// Today gives the practice queue of the user in the language. The due
// reviews come first, the most overdue first, then the new problems that
// Next would pick.
func Today(ctx context.Context, userID int64, language string) (Queue, error) {
	queue := Queue{Size: QueueSize, Items: []QueueItem{}}
	done, err := model.Query[models.PracticeAttempt]().
		WhereEq("user_id", userID).
		WhereEq("rated_on", models.StudyDay(date.Now(ctx))).
		Count(ctx)
	if err != nil {
		return queue, err
	}
	queue.Done = min(done, QueueSize)
	room := QueueSize - queue.Done
	if room == 0 {
		return queue, nil
	}

	ratings, err := Ratings(ctx, userID)
	if err != nil {
		return queue, err
	}
	reviews, err := DueReviews(ctx, userID)
	if err != nil {
		return queue, err
	}
	for _, r := range reviews.Due {
		if len(queue.Items) == room {
			break
		}
		if !r.Problem.Verified(language) {
			continue
		}
		expected := Expected(UserRating(ratings, r.Problem.Concepts.V), r.Problem.Rating)
		queue.Items = append(queue.Items, QueueItem{Problem: r.Problem, Review: true, Expected: expected})
	}

	picks, err := NextN(ctx, userID, language, room-len(queue.Items))
	if err != nil {
		return queue, err
	}
	for _, p := range picks {
		queue.Items = append(queue.Items, QueueItem{Problem: p.Problem, Expected: p.Expected})
	}
	return queue, nil
}

// Difficulty names how hard a problem is for the user from the expected
// success.
func Difficulty(expected float64) string {
	switch {
	case expected >= 0.8:
		return "Easy"
	case expected >= 0.6:
		return "Medium"
	default:
		return "Hard"
	}
}
