package models

import (
	"context"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
)

// LessonProgress is the progress of one user in one lesson. The key is the
// course slug and the lesson id (unique only in its course), not a path.
type LessonProgress struct {
	ID          int64      `json:"id"`
	UserID      int64      `json:"user_id"`
	CourseSlug  string     `json:"course_slug"`
	LessonID    string     `json:"lesson_id"`
	CompletedAt *time.Time `json:"completed_at"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func (LessonProgress) TableName() string {
	return "lesson_progress"
}

// CompleteLesson marks a lesson as done. It returns true only for the
// first completion, so XP is given one time.
func CompleteLesson(ctx context.Context, userID int64, courseSlug, lessonID string) (bool, error) {
	now := date.Now(ctx)
	if _, err := db.Table("lesson_progress").Upsert(ctx,
		[]db.Values{{"user_id": userID, "course_slug": courseSlug, "lesson_id": lessonID, "created_at": now, "updated_at": now}},
		[]string{"user_id", "course_slug", "lesson_id"},
		[]string{"updated_at"},
	); err != nil {
		return false, err
	}

	changed, err := db.Table("lesson_progress").
		WhereEq("user_id", userID).
		WhereEq("course_slug", courseSlug).
		WhereEq("lesson_id", lessonID).
		WhereNull("completed_at").
		Update(ctx, db.Values{"completed_at": now, "updated_at": now})

	return changed == 1, err
}

// CompletedLessons returns the ids of the done lessons of one course.
func CompletedLessons(ctx context.Context, userID int64, courseSlug string) (map[string]bool, error) {
	ids, err := model.Query[LessonProgress]().
		WhereEq("user_id", userID).
		WhereEq("course_slug", courseSlug).
		WhereNotNull("completed_at").
		Pluck[string](ctx, "lesson_id")
	if err != nil {
		return nil, err
	}

	done := make(map[string]bool, len(ids))
	for _, id := range ids {
		done[id] = true
	}
	return done, nil
}

// CourseActivity is the progress of one user in one course.
type CourseActivity struct {
	Done   int
	LastAt time.Time
}

// CourseActivities returns the number of done lessons and the time of the
// last completion for each course slug. A path adds up the counts of its
// courses, so a course in many paths shows the same progress in each one.
func CourseActivities(ctx context.Context, userID int64) (map[string]CourseActivity, error) {
	rows, err := model.Query[LessonProgress]().
		WhereEq("user_id", userID).
		WhereNotNull("completed_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}

	activities := map[string]CourseActivity{}
	for _, row := range rows {
		a := activities[row.CourseSlug]
		a.Done++
		if row.CompletedAt.After(a.LastAt) {
			a.LastAt = *row.CompletedAt
		}
		activities[row.CourseSlug] = a
	}
	return activities, nil
}
