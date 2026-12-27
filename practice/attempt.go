package practice

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/models"
)

// RecordAttempt saves one submit of a practice problem. The first attempt of
// the problem in the study day (Asia/Jakarta) is rated: it changes the user
// rating of each concept of the problem and the problem rating, and it
// gives the FSRS card of the problem its next review. Later
// attempts of the same problem on the same day change nothing. runID is 0
// when no run gave the attempt.
func RecordAttempt(ctx context.Context, userID, problemID int64, language string, runID int64, passed bool) (models.PracticeAttempt, error) {
	return db.TransactionValue(ctx, func(ctx context.Context) (models.PracticeAttempt, error) {
		now := date.Now(ctx)
		day := models.StudyDay(now)
		attempt := models.PracticeAttempt{
			UserID: userID, ProblemID: problemID, Language: language,
			Passed: passed, StudiedOn: day,
		}
		if runID != 0 {
			attempt.RunID = &runID
		}

		ratedToday, err := model.Query[models.PracticeAttempt]().
			WhereEq("user_id", userID).
			WhereEq("problem_id", problemID).
			WhereEq("rated_on", day).
			Exists(ctx)
		if err != nil {
			return attempt, err
		}
		if !ratedToday {
			attempt.RatedOn = &day
			if err := rate(ctx, &attempt); err != nil {
				return attempt, err
			}
			if err := schedule(ctx, &attempt, now); err != nil {
				return attempt, err
			}
		}
		return attempt, model.Create(ctx, &attempt)
	})
}

// rate changes the concept ratings of the user and the problem rating for
// a rated attempt, and keeps the expected success and the change on it.
func rate(ctx context.Context, attempt *models.PracticeAttempt) error {
	problem, err := model.Find[models.PracticeProblem](ctx, attempt.ProblemID)
	if err != nil {
		return err
	}
	ratings, err := Ratings(ctx, attempt.UserID)
	if err != nil {
		return err
	}
	concepts := problem.Concepts.V
	if len(concepts) == 0 {
		concepts = DefaultInfo.Concepts
	}
	user := UserRating(ratings, concepts)
	userChange, problemChange := UpdateElo(user, problem.Rating, attempt.Passed)
	attempt.Expected = Expected(user, problem.Rating)
	attempt.RatingChange = userChange

	now := date.Now(ctx)
	rows := make([]db.Values, len(concepts))
	for i, c := range concepts {
		rows[i] = db.Values{
			"user_id": attempt.UserID, "concept": c,
			"rating":     startRating(ratings, c) + userChange,
			"attempts":   0,
			"created_at": now, "updated_at": now,
		}
	}
	if _, err := db.Table("practice_ratings").Upsert(ctx, rows, []string{"user_id", "concept"}, []string{"rating", "updated_at"}); err != nil {
		return err
	}
	if _, err := db.Table("practice_ratings").
		WhereEq("user_id", attempt.UserID).
		WhereIn("concept", concepts).
		Increment(ctx, "attempts", 1); err != nil {
		return err
	}
	_, err = db.Table("practice_problems").WhereEq("id", problem.ID).
		Update(ctx, db.Values{"rating": problem.Rating + problemChange, "updated_at": now})
	return err
}

// Flag marks a problem as bad for one user. The problem leaves that
// user's pick and review queue. When an admin flags it, it leaves the
// shared bank for everyone. A second flag keeps the first time and reason.
func Flag(ctx context.Context, user models.User, problemID int64, reason string) error {
	now := date.Now(ctx)
	if _, err := db.Table("practice_flags").InsertOrIgnore(ctx, db.Values{
		"user_id": user.ID, "problem_id": problemID, "reason": reason, "created_at": now, "updated_at": now,
	}); err != nil {
		return err
	}
	if !user.IsAdmin {
		return nil
	}
	_, err := db.Table("practice_problems").
		WhereEq("id", problemID).
		WhereNull("flagged_at").
		Update(ctx, db.Values{"flagged_at": now, "flag_reason": reason, "updated_at": now})
	return err
}

// flaggedBy returns the ids of the problems that the user flagged.
func flaggedBy(ctx context.Context, userID int64) ([]int64, error) {
	return db.Table("practice_flags").WhereEq("user_id", userID).Pluck[int64](ctx, "problem_id")
}
