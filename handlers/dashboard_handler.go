package handlers

import (
	"cmp"
	"slices"
	"strings"

	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/practice"
	"app/services"
)

type DashboardHandler struct{}

func NewDashboardHandler() *DashboardHandler {
	return &DashboardHandler{}
}

// homeLesson is the lesson that the home page offers: the next open lesson
// of the course to continue.
type homeLesson struct {
	Course       string `json:"course"`
	CourseTitle  string `json:"courseTitle"`
	ChapterTitle string `json:"chapterTitle"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	Position     int    `json:"position"`
	Total        int    `json:"total"`
	Done         int    `json:"done"`
}

// Show is the home page. It sends a user who did not finish onboarding to
// onboarding first.
func (h *DashboardHandler) Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.OnboardedAt == nil {
		return web.RedirectRoute("onboarding.show")
	}

	catalog, activities, err := pathData(r)
	if err != nil {
		return web.Fail(err)
	}
	reviews, err := practice.DueReviews(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}

	path, slug, latest := homeCourse(catalog, activities, user)
	var next *homeLesson
	street := []courseChapter{}
	if shown := cmp.Or(slug, latest); shown != "" {
		if next, street, err = homeStreet(r, shown); err != nil {
			return web.Fail(err)
		}
	}
	// The course that the student just finished, until the next completion.
	finished := ""
	if i := slices.IndexFunc(catalog.Courses, func(c content.CourseSummary) bool { return c.Slug == latest }); i != -1 &&
		activities[latest].Done >= catalog.Courses[i].LessonCount {
		finished = catalog.Courses[i].Title
	}

	head.Merge(r, head.Head{Title: "Home"})
	return inertia.Render("Dashboard", inertia.Props{
		"firstName": firstName(user.Name),
		"started":   len(activities) > 0,
		"next":      next,
		"street":    street,
		"finished":  finished,
		"path":      path,
		"reviews":   len(reviews.Due),
	})
}

// homeCourse picks the course to continue and the path to show. The course
// is the open course with the most recent completion. A completion from
// before the choice of a path counts only in the courses of that path. When
// no course is open, it is the current course of the path of the last
// completion, or of the first path on day one. The slug is "" when that path
// is done. The latest course is the one with the last completion.
func homeCourse(catalog content.Catalog, activities map[string]models.CourseActivity, user *models.User) (path *pathSummary, slug, latest string) {
	chosen := slices.IndexFunc(catalog.Paths, func(p content.Path) bool { return p.ID == user.PathID })
	open := chosen != -1 && user.PathChosenAt != nil &&
		currentCourse(summarizePath(catalog.Paths[chosen], catalog.Courses, activities)) != ""
	for _, c := range catalog.Courses {
		a, ok := activities[c.Slug]
		if !ok {
			continue
		}
		left := open && a.LastAt.Before(*user.PathChosenAt) && !slices.Contains(catalog.Paths[chosen].Courses, c.Slug)
		if a.Done < c.LessonCount && !left && (slug == "" || a.LastAt.After(activities[slug].LastAt)) {
			slug = c.Slug
		}
		if latest == "" || a.LastAt.After(activities[latest].LastAt) {
			latest = c.Slug
		}
	}

	if len(catalog.Paths) == 0 {
		return nil, slug, latest
	}
	followed := followedPath(catalog, activities, user.PathID, cmp.Or(slug, latest))
	if slug == "" {
		if c := slices.IndexFunc(followed.Courses, func(c pathCourse) bool { return c.State == stateCurrent }); c != -1 {
			slug = followed.Courses[c].Slug
		}
	}
	return &followed, slug, latest
}

// followedPath gives the path that the student chose. Without a choice, it
// guesses, because paths share courses: of the paths with the course, it is
// the one with the most done lessons, then the first one. Without such a
// path, it is the first path. The order of the courses tells nothing here,
// because students jump over courses.
func followedPath(catalog content.Catalog, activities map[string]models.CourseActivity, chosen, course string) pathSummary {
	best := -1
	paths := make([]pathSummary, len(catalog.Paths))
	for i, p := range catalog.Paths {
		paths[i] = summarizePath(p, catalog.Courses, activities)
		if p.ID == chosen {
			return paths[i]
		}
		if !slices.Contains(p.Courses, course) {
			continue
		}
		if best == -1 || paths[i].DoneLessons > paths[best].DoneLessons {
			best = i
		}
	}
	return paths[max(best, 0)]
}

// streetLength is the number of chapters in the scene of the home page.
const streetLength = 3

// homeStreet returns the first lesson in course order that is not done, and
// the chapters around it: the previous, the current and the next one. When
// the course is done, the lesson is nil and the chapters are the last ones.
func homeStreet(r *web.Request, slug string) (*homeLesson, []courseChapter, error) {
	store := services.From(r).Content
	course, err := store.Course(slug)
	if err != nil {
		return nil, nil, err
	}
	entries, err := store.Search()
	if err != nil {
		return nil, nil, err
	}
	done, err := models.CompletedLessons(r, models.CurrentUser(r).ID, slug)
	if err != nil {
		return nil, nil, err
	}

	chapters, current := courseOutline(course, entries, done)
	at := slices.IndexFunc(chapters, func(c courseChapter) bool { return c.State == stateCurrent })
	first := len(chapters) - streetLength
	if at != -1 {
		first = min(first, at-1)
	}
	first = max(first, 0)
	street := chapters[first:min(first+streetLength, len(chapters))]
	if current == nil {
		return nil, street, nil
	}

	ids := course.LessonIDs()
	return &homeLesson{
		Course:       slug,
		CourseTitle:  course.Title,
		ChapterTitle: chapters[at].Title,
		ID:           current.ID,
		Title:        current.Title,
		Kind:         current.Kind,
		Position:     slices.Index(ids, current.ID) + 1,
		Total:        len(ids),
		Done:         min(len(done), len(ids)),
	}, street, nil
}

func firstName(name string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(name), " ")
	return first
}
