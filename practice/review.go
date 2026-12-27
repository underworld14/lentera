package practice

import (
	"context"
	"errors"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// ReviewsPerDay is the most reviews that the queue gives in one study day.
const ReviewsPerDay = 20

// scheduler is the FSRS scheduler of the reviews. Only one attempt of a
// problem in a day is rated, so the short-term steps in minutes are off.
var scheduler = func() *fsrs.FSRS {
	p := fsrs.DefaultParam()
	p.EnableShortTerm = false
	return fsrs.NewFSRS(p)
}()

// schedule gives a rated attempt to the FSRS card of the problem: Good for
// a pass, Again for a fail. The first attempt makes the card. The attempt
// is a review when the card was due in the study day.
func schedule(ctx context.Context, attempt *models.PracticeAttempt, now time.Time) error {
	card := fsrs.NewCard(now)
	row, err := model.Query[models.PracticeReview]().
		WhereEq("user_id", attempt.UserID).
		WhereEq("problem_id", attempt.ProblemID).
		First(ctx)
	switch _, missing := errors.AsType[*db.NotFoundError](err); {
	case missing:
	case err != nil:
		return err
	default:
		card = row.Card.V
		attempt.Review = row.Due.Before(models.StudyDayEnd(now))
	}

	grade := fsrs.Again
	if attempt.Passed {
		grade = fsrs.Good
	}
	next, err := scheduler.Next(card, now, grade)
	if err != nil {
		return err
	}
	_, err = db.Table("practice_reviews").Upsert(ctx, []db.Values{{
		"user_id": attempt.UserID, "problem_id": attempt.ProblemID,
		"card": db.NewJSON(next.Card), "due": next.Card.Due.UTC(),
		"created_at": now, "updated_at": now,
	}}, []string{"user_id", "problem_id"}, []string{"card", "due", "updated_at"})
	return err
}

// ReviewQueue is the review queue of a user for the study day.
type ReviewQueue struct {
	Limit int
	// Done counts the rated reviews of the day. Due holds the problems
	// due by the end of the day, up to Limit minus Done. Waiting counts
	// the due problems that the limit keeps out.
	Done    int
	Due     []Review
	Waiting int
}

// Review is one problem in the review queue.
type Review struct {
	Problem models.PracticeProblem
	Due     time.Time
	Reps    uint64
	Lapses  uint64
}

// DueReviews gives the review queue of the user: the verified, not flagged
// problems whose card is due by the end of the study day (Asia/Jakarta),
// the most overdue first, at most ReviewsPerDay rated reviews in a day.
func DueReviews(ctx context.Context, userID int64) (ReviewQueue, error) {
	now := date.Now(ctx)
	queue := ReviewQueue{Limit: ReviewsPerDay, Due: []Review{}}
	done, err := model.Query[models.PracticeAttempt]().
		WhereEq("user_id", userID).
		WhereEq("studied_on", models.StudyDay(now)).
		WhereNotNull("rated_on").
		WhereEq("review", true).
		Count(ctx)
	if err != nil {
		return queue, err
	}
	queue.Done = done

	rows, err := model.Query[models.PracticeReview]().
		WhereEq("user_id", userID).
		Where("due", "<", models.StudyDayEnd(now).UTC()).
		OrderBy("due").
		OrderBy("id").
		Get(ctx)
	if err != nil {
		return queue, err
	}
	problems, err := reviewProblems(ctx, userID, rows)
	if err != nil {
		return queue, err
	}

	room := max(ReviewsPerDay-done, 0)
	for _, r := range rows {
		problem, ok := problems[r.ProblemID]
		if !ok {
			continue
		}
		if len(queue.Due) == room {
			queue.Waiting++
			continue
		}
		queue.Due = append(queue.Due, Review{Problem: problem, Due: r.Due, Reps: r.Card.V.Reps, Lapses: r.Card.V.Lapses})
	}
	return queue, nil
}

// reviewProblems gives the verified, not flagged problems of the rows by id.
func reviewProblems(ctx context.Context, userID int64, rows []models.PracticeReview) (map[int64]models.PracticeProblem, error) {
	byID := map[int64]models.PracticeProblem{}
	if len(rows) == 0 {
		return byID, nil
	}
	ids := make([]int64, len(rows))
	for i, r := range rows {
		ids[i] = r.ProblemID
	}
	flagged, err := flaggedBy(ctx, userID)
	if err != nil {
		return nil, err
	}
	problems, err := model.Query[models.PracticeProblem]().
		WhereIn("id", ids).
		WhereEq("status", models.ProblemVerified).
		WhereNull("flagged_at").
		WhereNotIn("id", flagged).
		Get(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range problems {
		byID[p.ID] = p
	}
	return byID, nil
}

// Memory is how well the user remembers the problems of a concept.
type Memory struct {
	// Strength is the mean FSRS retrievability of the cards, from 0 to 1.
	Strength float64
	// Due is the time of the first review.
	Due time.Time
}

// Memories gives the memory of the user in each concept that has a card.
func Memories(ctx context.Context, userID int64) (map[string]Memory, error) {
	rows, err := model.Query[models.PracticeReview]().WhereEq("user_id", userID).OrderBy("due").Get(ctx)
	if err != nil {
		return nil, err
	}
	problems, err := reviewProblems(ctx, userID, rows)
	if err != nil {
		return nil, err
	}

	now := date.Now(ctx)
	memories, cards := map[string]Memory{}, map[string]int{}
	for _, r := range rows {
		problem, ok := problems[r.ProblemID]
		if !ok {
			continue
		}
		strength, err := scheduler.Retrievability(r.Card.V, now)
		if err != nil {
			return nil, err
		}
		for _, c := range problem.Concepts.V {
			m := memories[c]
			if cards[c] == 0 {
				m.Due = r.Due
			}
			cards[c]++
			m.Strength += (strength - m.Strength) / float64(cards[c])
			memories[c] = m
		}
	}
	return memories, nil
}
