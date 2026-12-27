package handlers

import (
	"errors"
	"net/http"
	"slices"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/services"
)

// Progress states of a course in a path. A started course has done lessons
// but is not current.
const (
	stateStarted = "started"
	stateTodo    = "todo"
)

type PathsHandler struct{}

func NewPathsHandler() *PathsHandler {
	return &PathsHandler{}
}

type pathCourse struct {
	Slug     string `json:"slug"`
	Title    string `json:"title"`
	Language string `json:"language"`
	Lessons  int    `json:"lessons"`
	Done     int    `json:"done"`
	Percent  int    `json:"percent"`
	State    string `json:"state"`
}

type pathSummary struct {
	ID          string       `json:"id"`
	Title       string       `json:"title"`
	Languages   []string     `json:"languages"`
	Lessons     int          `json:"lessons"`
	DoneLessons int          `json:"doneLessons"`
	DoneCourses int          `json:"doneCourses"`
	Percent     int          `json:"percent"`
	Courses     []pathCourse `json:"courses"`
}

// pathCard is a path on the index page. Recent marks the one path that the
// home page shows, so the page has one main action.
type pathCard struct {
	pathSummary
	Next   *nextLesson `json:"next"`
	Recent bool        `json:"recent"`
}

type nextLesson struct {
	Course string `json:"course"`
	ID     string `json:"id"`
	Number string `json:"number"`
}

// Index shows all learning paths with the progress of the current user.
func (h *PathsHandler) Index(r *web.Request) *web.Response {
	catalog, activities, err := pathData(r)
	if err != nil {
		return web.Fail(err)
	}

	paths := make([]pathSummary, 0, len(catalog.Paths))
	cards := make([]pathCard, 0, len(catalog.Paths))
	nexts := map[string]*nextLesson{}
	chosen := models.CurrentUser(r).PathID
	followed, _, _ := homeCourse(catalog, activities, chosen)
	for _, p := range catalog.Paths {
		path := summarizePath(p, catalog.Courses, activities)
		card := pathCard{pathSummary: path, Recent: path.ID == followed.ID && (path.DoneLessons > 0 || path.ID == chosen)}
		if slug := currentCourse(path); slug != "" {
			if _, ok := nexts[slug]; !ok {
				if nexts[slug], err = firstOpenLesson(r, slug); err != nil {
					return web.Fail(err)
				}
			}
			card.Next = nexts[slug]
		}
		paths = append(paths, path)
		cards = append(cards, card)
	}

	head.Merge(r, head.Head{Title: "Career paths"})
	return inertia.Render("Paths/Index", inertia.Props{
		"paths":  cards,
		"shared": sharedCourses(paths),
	})
}

// Show shows the courses of one path in order, with the lesson to continue.
func (h *PathsHandler) Show(r *web.Request) *web.Response {
	catalog, activities, err := pathData(r)
	if err != nil {
		return web.Fail(err)
	}
	i := slices.IndexFunc(catalog.Paths, func(p content.Path) bool { return p.ID == r.PathValue("path") })
	if i == -1 {
		return web.Abort(http.StatusNotFound)
	}
	path := summarizePath(catalog.Paths[i], catalog.Courses, activities)

	var next *nextLesson
	if slug := currentCourse(path); slug != "" {
		next, err = firstOpenLesson(r, slug)
		if err != nil {
			return web.Fail(err)
		}
	}

	head.Merge(r, head.Head{Title: path.Title})
	return inertia.Render("Paths/Show", inertia.Props{
		"path": path,
		"next": next,
	})
}

// FollowedPathHandler saves the path that the student chose.
type FollowedPathHandler struct{}

func NewFollowedPathHandler() *FollowedPathHandler {
	return &FollowedPathHandler{}
}

// Update saves the path and goes to the lesson to continue. A done path goes
// to its own page.
func (h *FollowedPathHandler) Update(r *web.Request) *web.Response {
	catalog, activities, err := pathData(r)
	if err != nil {
		return web.Fail(err)
	}
	i := slices.IndexFunc(catalog.Paths, func(p content.Path) bool { return p.ID == r.PathValue("path") })
	if i == -1 {
		return web.Abort(http.StatusNotFound)
	}
	path := summarizePath(catalog.Paths[i], catalog.Courses, activities)
	if err := models.FollowPath(r, models.CurrentUser(r).ID, path.ID); err != nil {
		return web.Fail(err)
	}
	if slug := currentCourse(path); slug != "" {
		next, err := firstOpenLesson(r, slug)
		if err != nil {
			return web.Fail(err)
		}
		if next != nil {
			return web.RedirectRoute("lessons.show", "course", next.Course, "lesson", next.ID)
		}
	}
	return web.RedirectRoute("paths.show", "path", path.ID)
}

func pathData(r *web.Request) (content.Catalog, map[string]models.CourseActivity, error) {
	catalog, err := services.From(r).Content.Catalog()
	if err != nil {
		return content.Catalog{}, nil, err
	}
	activities, err := models.CourseActivities(r, models.CurrentUser(r).ID)
	return catalog, activities, err
}

// summarizePath adds up the progress of the courses of a path. Courses that
// are not in the catalog are left out. The current course is the open course
// with the most recent completion, or else the first open course.
func summarizePath(p content.Path, summaries []content.CourseSummary, activities map[string]models.CourseActivity) pathSummary {
	path := pathSummary{ID: p.ID, Title: p.Title, Languages: []string{}, Courses: make([]pathCourse, 0, len(p.Courses))}
	current := -1
	for _, slug := range p.Courses {
		s := slices.IndexFunc(summaries, func(c content.CourseSummary) bool { return c.Slug == slug })
		if s == -1 {
			continue
		}
		summary := summaries[s]
		activity := activities[slug]
		course := pathCourse{Slug: slug, Title: summary.Title, Language: summary.Language, Lessons: summary.LessonCount, Done: min(activity.Done, summary.LessonCount)}
		course.Percent = percent(course.Done, course.Lessons)
		switch {
		case course.Lessons > 0 && course.Done == course.Lessons:
			course.State = stateDone
			path.DoneCourses++
		case course.Done > 0:
			course.State = stateStarted
		default:
			course.State = stateTodo
		}
		if course.State != stateDone && (current == -1 || activity.LastAt.After(activities[path.Courses[current].Slug].LastAt)) {
			current = len(path.Courses)
		}
		if summary.Language != "" && !slices.Contains(path.Languages, summary.Language) {
			path.Languages = append(path.Languages, summary.Language)
		}
		path.Lessons += course.Lessons
		path.DoneLessons += course.Done
		path.Courses = append(path.Courses, course)
	}
	if current != -1 {
		path.Courses[current].State = stateCurrent
	}
	path.Percent = percent(path.DoneLessons, path.Lessons)
	return path
}

// currentCourse returns the slug of the course to continue, or "" when the
// path is done.
func currentCourse(path pathSummary) string {
	if c := slices.IndexFunc(path.Courses, func(c pathCourse) bool { return c.State == stateCurrent }); c != -1 {
		return path.Courses[c].Slug
	}
	return ""
}

// sharedCourses returns the courses that are in every path. With one path
// or less there is nothing to share.
func sharedCourses(paths []pathSummary) []pathCourse {
	shared := []pathCourse{}
	if len(paths) < 2 {
		return shared
	}
	for _, course := range paths[0].Courses {
		inAll := true
		for _, p := range paths[1:] {
			if !slices.ContainsFunc(p.Courses, func(c pathCourse) bool { return c.Slug == course.Slug }) {
				inAll = false
				break
			}
		}
		if inAll {
			if course.State == stateCurrent {
				course.State = stateTodo
				if course.Done > 0 {
					course.State = stateStarted
				}
			}
			shared = append(shared, course)
		}
	}
	return shared
}

// firstOpenLesson returns the first lesson in course order that is not done.
func firstOpenLesson(r *web.Request, slug string) (*nextLesson, error) {
	course, err := services.From(r).Content.Course(slug)
	if errors.Is(err, content.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	done, err := models.CompletedLessons(r, models.CurrentUser(r).ID, slug)
	if err != nil {
		return nil, err
	}
	for _, ch := range course.Chapters {
		for _, id := range ch.Lessons {
			if !done[id] {
				return &nextLesson{Course: slug, ID: id, Number: lessonNumber(id)}, nil
			}
		}
	}
	return nil, nil
}

// percent rounds down, so a path shows 100% only when it is done.
func percent(done, total int) int {
	if total == 0 {
		return 0
	}
	return done * 100 / total
}
