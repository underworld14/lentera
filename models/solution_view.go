package models

import (
	"context"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// RecordSolutionView notes that a user saw the solution of a lesson.
func RecordSolutionView(ctx context.Context, userID int64, courseSlug, lessonID string) error {
	now := date.Now(ctx)
	_, err := db.Table("solution_views").InsertOrIgnore(ctx, db.Values{
		"user_id":     userID,
		"course_slug": courseSlug,
		"lesson_id":   lessonID,
		"created_at":  now,
		"updated_at":  now,
	})
	return err
}

// SawSolution tells if a user saw the solution of a lesson.
func SawSolution(ctx context.Context, userID int64, courseSlug, lessonID string) (bool, error) {
	n, err := db.Table("solution_views").
		WhereEq("user_id", userID).
		WhereEq("course_slug", courseSlug).
		WhereEq("lesson_id", lessonID).
		Count(ctx)
	return n > 0, err
}
