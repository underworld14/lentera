package practice

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"go.laravel.com/model"

	"app/models"
	"app/services"
)

// ConceptLessons reads the unlock file: each concept with the lessons that
// unlock it, as "course-slug/lesson-id". A missing file gives an empty map,
// so all concepts are unlocked.
func ConceptLessons(path string) (map[string][]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) || path == "" {
		return map[string][]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var m map[string][]string
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("practice: parse %s: %w", path, err)
	}
	return m, nil
}

// Locked gives each locked concept of the user with the lessons that the
// user must still complete. A concept unlocks when the user completed all
// its lessons. A concept that the unlock file does not list is unlocked.
func Locked(ctx context.Context, userID int64) (map[string][]string, error) {
	need, err := ConceptLessons(services.From(ctx).PracticeConcepts)
	if err != nil {
		return nil, err
	}
	locked := map[string][]string{}
	if len(need) == 0 {
		return locked, nil
	}
	done, err := completedLessons(ctx, userID)
	if err != nil {
		return nil, err
	}
	for concept, lessons := range need {
		for _, ref := range lessons {
			if !done[ref] {
				locked[concept] = append(locked[concept], ref)
			}
		}
	}
	return locked, nil
}

func completedLessons(ctx context.Context, userID int64) (map[string]bool, error) {
	rows, err := model.Query[models.LessonProgress]().
		WhereEq("user_id", userID).
		WhereNotNull("completed_at").
		Get(ctx)
	if err != nil {
		return nil, err
	}
	done := make(map[string]bool, len(rows))
	for _, p := range rows {
		done[p.CourseSlug+"/"+p.LessonID] = true
	}
	return done, nil
}

// unlocked tells that no concept of the problem is locked.
func unlocked(locked map[string][]string, concepts []string) bool {
	for _, c := range concepts {
		if len(locked[c]) > 0 {
			return false
		}
	}
	return true
}
