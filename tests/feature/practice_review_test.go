package feature_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/open-spaced-repetition/go-fsrs/v4"
	"go.laravel.com/db"
	"go.laravel.com/model"

	"app/database/factories"
	"app/models"
	"app/practice"
	"app/runner"
	"app/services"
	"app/tests"
)

// New test file: the FSRS review queue of LEN-055 had no tests.

type reviewQueue struct {
	Limit   int `json:"limit"`
	Done    int `json:"done"`
	Waiting int `json:"waiting"`
	Due     []struct {
		ProblemID int64     `json:"problemId"`
		Slug      string    `json:"slug"`
		Languages []string  `json:"languages"`
		Due       time.Time `json:"due"`
		Reps      int       `json:"reps"`
		Lapses    int       `json:"lapses"`
	} `json:"due"`
}

func TestAnAttemptSchedulesTheNextReview(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, 12, 14, 9, 0, 0, 0, models.StudyZone))
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	p := practiceProblem(t, client, "target", 850, "basics")

	first := practiceSubmit(t, as, p.ID, "solved")
	if !first.Practice.Rated || first.Practice.Review || first.Practice.NextReview == nil {
		t.Fatalf("first attempt = %+v", *first.Practice)
	}
	due := *first.Practice.NextReview
	if days := due.Sub(client.Now()).Hours() / 24; days < 1 {
		t.Fatalf("a pass of a new problem is due in %.1f days", days)
	}

	// The card is not due today, and an unrated attempt does not move it.
	practiceSubmit(t, as, p.ID, "package practice\n")
	q := as.GetJSON("/practice/reviews").AssertOK().JSON[reviewQueue]()
	if q.Limit != 20 || q.Done != 0 || len(q.Due) != 0 {
		t.Fatalf("queue today = %+v", q)
	}
	card, _ := model.Query[models.PracticeReview]().WhereEq("problem_id", p.ID).First(client.Context())
	if !card.Due.Equal(due) || card.Card.V.Reps != 1 {
		t.Fatalf("card after the unrated attempt = %+v", card)
	}

	// Early on the due day (Asia/Jakarta) the card is in the queue, though
	// its due time is later in that day.
	dueDay := due.In(models.StudyZone)
	client.TravelTo(time.Date(dueDay.Year(), dueDay.Month(), dueDay.Day(), 0, 30, 0, 0, models.StudyZone))
	q = as.GetJSON("/practice/reviews").JSON[reviewQueue]()
	if len(q.Due) != 1 || q.Due[0].Slug != "target" || q.Due[0].Reps != 1 || q.Due[0].Languages[0] != "go" {
		t.Fatalf("queue on the due day = %+v", q)
	}

	// A failed review is a lapse, and the queue counts it as done.
	review := practiceSubmit(t, as, p.ID, "package practice\n")
	if !review.Practice.Rated {
		t.Fatalf("review = %+v", *review.Practice)
	}
	client.AssertDatabaseHas("practice_attempts", map[string]any{"user_id": user.ID, "review": true, "passed": false})
	q = as.GetJSON("/practice/reviews").JSON[reviewQueue]()
	if q.Done != 1 || len(q.Due) != 0 {
		t.Fatalf("queue after the review = %+v", q)
	}
	card, _ = model.Query[models.PracticeReview]().WhereEq("problem_id", p.ID).First(client.Context())
	if card.Card.V.Lapses != 1 || card.Card.V.Reps != 2 {
		t.Errorf("card after the lapse = %+v", card.Card.V)
	}
}

func TestTheReviewQueueHoldsTwentyReviewsADay(t *testing.T) {
	client := tests.New(t)
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, models.StudyZone)
	client.TravelTo(now)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	ctx := client.Context()

	var ids []int64
	for i := range 22 {
		p := practiceProblem(t, client, fmt.Sprintf("p%02d", i), 900, "basics")
		ids = append(ids, p.ID)
		card := fsrs.NewCard(now.AddDate(0, 0, -5))
		card.Due = now.Add(-time.Duration(22-i) * time.Hour)
		if err := db.Table("practice_reviews").Insert(ctx, db.Values{
			"user_id": user.ID, "problem_id": p.ID, "card": db.NewJSON(card), "due": card.Due.UTC(),
			"created_at": now, "updated_at": now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	// A problem that is no longer verified leaves the queue.
	if _, err := db.Table("practice_problems").WhereEq("id", ids[21]).Update(ctx, db.Values{"status": models.ProblemRejected}); err != nil {
		t.Fatal(err)
	}

	q := as.GetJSON("/practice/reviews").JSON[reviewQueue]()
	if len(q.Due) != 20 || q.Waiting != 1 || q.Due[0].Slug != "p00" {
		t.Fatalf("queue = %d due, %d waiting, first %+v", len(q.Due), q.Waiting, q.Due[0])
	}

	for _, id := range ids[:5] {
		if _, err := practice.RecordAttempt(ctx, user.ID, id, "go", 0, true); err != nil {
			t.Fatal(err)
		}
	}
	q = as.GetJSON("/practice/reviews").JSON[reviewQueue]()
	if q.Done != 5 || len(q.Due) != 15 || q.Waiting != 1 || q.Due[0].Slug != "p05" {
		t.Fatalf("queue after 5 reviews = %d done, %d due, %d waiting", q.Done, len(q.Due), q.Waiting)
	}

	// The next study day gives room for 20 again.
	client.TravelTo(time.Date(2026, 12, 21, 0, 1, 0, 0, models.StudyZone))
	q = as.GetJSON("/practice/reviews").JSON[reviewQueue]()
	if q.Done != 0 || len(q.Due) != 16 || q.Waiting != 0 {
		t.Fatalf("queue the next day = %d done, %d due, %d waiting", q.Done, len(q.Due), q.Waiting)
	}
}
