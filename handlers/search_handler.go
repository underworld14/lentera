package handlers

import (
	"cmp"
	"slices"
	"strings"

	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/content"
	"app/services"
)

// Search limits keep the dialog short. The user types more to narrow it.
const (
	searchLessonLimit = 8
	searchCourseLimit = 4
)

type SearchHandler struct{}

func NewSearchHandler() *SearchHandler {
	return &SearchHandler{}
}

type SearchQuery struct {
	Q string `json:"q"`
}

func (f *SearchQuery) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Q, rule.Max(100)),
	)
}

type searchLesson struct {
	CourseSlug   string `json:"courseSlug"`
	CourseTitle  string `json:"courseTitle"`
	ID           string `json:"id"`
	Number       string `json:"number"`
	Title        string `json:"title"`
	ChapterTitle string `json:"chapterTitle"`
	Kind         string `json:"kind"`
}

type searchCourse struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Lessons int    `json:"lessons"`
}

type searchResults struct {
	Lessons []searchLesson `json:"lessons"`
	Courses []searchCourse `json:"courses"`
}

// Index finds lessons and courses whose text holds every word of q.
func (h *SearchHandler) Index(r *web.Request) *web.Response {
	query, err := r.Query[SearchQuery]()
	if err != nil {
		return web.Fail(err)
	}
	results := searchResults{Lessons: []searchLesson{}, Courses: []searchCourse{}}
	terms := strings.Fields(strings.ToLower(query.Q))
	if len(terms) == 0 {
		return web.JSON(results)
	}

	store := services.From(r).Content
	catalog, err := store.Catalog()
	if err != nil {
		return web.Fail(err)
	}
	entries, err := store.Search()
	if err != nil {
		return web.Fail(err)
	}

	courseTitles := make(map[string]string, len(catalog.Courses))
	var courses []scored[searchCourse]
	for _, c := range catalog.Courses {
		courseTitles[c.Slug] = c.Title
		if score := searchScore(terms, c.Title, c.Slug); score > 0 {
			courses = append(courses, scored[searchCourse]{score, searchCourse{Slug: c.Slug, Title: c.Title, Lessons: c.LessonCount}})
		}
	}

	var lessons []scored[searchLesson]
	for _, e := range entries {
		courseTitle := cmp.Or(courseTitles[e.CourseSlug], e.CourseSlug)
		if score := searchScore(terms, e.Title, e.ChapterTitle+" "+courseTitle+" "+e.LessonID); score > 0 {
			lessons = append(lessons, scored[searchLesson]{score, lessonResult(e, courseTitle)})
		}
	}

	results.Lessons = best(lessons, searchLessonLimit)
	results.Courses = best(courses, searchCourseLimit)
	return web.JSON(results)
}

func lessonResult(e content.SearchEntry, courseTitle string) searchLesson {
	return searchLesson{
		CourseSlug:   e.CourseSlug,
		CourseTitle:  courseTitle,
		ID:           e.LessonID,
		Number:       lessonNumber(e.LessonID),
		Title:        cmp.Or(e.Title, e.LessonID),
		ChapterTitle: e.ChapterTitle,
		Kind:         e.Kind,
	}
}

type scored[T any] struct {
	score int
	item  T
}

// best sorts by score and keeps content order for equal scores.
func best[T any](rows []scored[T], limit int) []T {
	slices.SortStableFunc(rows, func(a, b scored[T]) int { return b.score - a.score })
	out := make([]T, 0, min(len(rows), limit))
	for _, row := range rows[:min(len(rows), limit)] {
		out = append(out, row.item)
	}
	return out
}

// searchScore is 0 when a term is in neither text. A match in the title
// scores higher than a match in the other text, and a match at the start
// of a title word scores higher than a match inside a word.
func searchScore(terms []string, title, other string) int {
	title = strings.ToLower(title)
	other = strings.ToLower(other)
	words := strings.FieldsFunc(title, func(r rune) bool { return !isWordRune(r) })
	score := 0
	for _, term := range terms {
		switch {
		case slices.ContainsFunc(words, func(w string) bool { return strings.HasPrefix(w, term) }):
			score += 3
		case strings.Contains(title, term):
			score += 2
		case strings.Contains(other, term):
			score++
		default:
			return 0
		}
	}
	return score
}

func isWordRune(r rune) bool {
	return r == '_' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r > 127
}
