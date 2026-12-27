package handlers

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/models"
	"app/practice"
	"app/services"
	"app/tutor"
)

// PracticeFeatures turns on the parts of the practice pages that need more
// than the problem bank. Generate and Explain need an LLM key and model.
// The problem page turns ReviewAI on when the problem has a buggy variant.
type PracticeFeatures struct {
	Generate bool `json:"generate"`
	Flag     bool `json:"flag"`
	ReviewAI bool `json:"reviewAI"`
	Explain  bool `json:"explain"`
}

func practiceFeatures(r *web.Request) PracticeFeatures {
	s := services.From(r)
	return PracticeFeatures{
		Generate: tutor.Ready(s.Generator),
		Flag:     true,
		Explain:  tutor.Ready(s.Tutor),
	}
}

// practiceLanguage gives the language of the practice pages. A language in
// the query is kept in the session, so the next page uses it too.
func practiceLanguage(r *web.Request) string {
	if l := r.URL.Query().Get("language"); slices.Contains(practice.Languages, l) {
		r.Session().Put("practice.language", l)
		return l
	}
	if l, ok := r.Session().Get("practice.language").(string); ok && slices.Contains(practice.Languages, l) {
		return l
	}
	return practice.Languages[0]
}

// PracticeQueueItemView is one problem of today's queue.
type PracticeQueueItemView struct {
	ProblemID  int64    `json:"problemId"`
	Title      string   `json:"title"`
	Concepts   []string `json:"concepts"`
	Review     bool     `json:"review"`
	Difficulty string   `json:"difficulty"`
	Generated  bool     `json:"generated"`
	URL        string   `json:"url"`
}

type PracticeQueueView struct {
	Size  int                     `json:"size"`
	Done  int                     `json:"done"`
	Items []PracticeQueueItemView `json:"items"`
}

// PracticeLessonLink is a lesson that unlocks a concept.
type PracticeLessonLink struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// PracticeSkillView is one concept on the skill map.
type PracticeSkillView struct {
	Concept string               `json:"concept"`
	Rating  float64              `json:"rating"`
	Rated   bool                 `json:"rated"`
	Solved  int                  `json:"solved"`
	Locked  bool                 `json:"locked"`
	Lessons []PracticeLessonLink `json:"lessons"`
	// Next is the URL of the best new problem in the concept, or empty.
	Next string `json:"next"`
	// Memory is nil when the user has no review card in the concept.
	Memory *PracticeMemoryView `json:"memory"`
}

// PracticeMemoryView is how well the user remembers a concept.
type PracticeMemoryView struct {
	Strength float64 `json:"strength"`
	// ReviewIn is the number of study days to the next review: 0 is today.
	ReviewIn int `json:"reviewIn"`
	// Review is the URL of the due problem, or empty.
	Review string `json:"review"`
}

func practiceProblemURL(id int64, language string) string {
	return fmt.Sprintf("/practice/problems/%d?language=%s", id, language)
}

// generated tells a problem that a model wrote from an imported one.
func generated(p models.PracticeProblem) bool {
	return !strings.HasPrefix(p.Source, practice.ExercismSource)
}

func queueView(q practice.Queue, language string) PracticeQueueView {
	view := PracticeQueueView{Size: q.Size, Done: q.Done, Items: []PracticeQueueItemView{}}
	for _, item := range q.Items {
		view.Items = append(view.Items, PracticeQueueItemView{
			ProblemID: item.Problem.ID, Title: item.Problem.Title, Concepts: item.Problem.Concepts.V,
			Review: item.Review, Difficulty: practice.Difficulty(item.Expected),
			Generated: generated(item.Problem),
			URL:       practiceProblemURL(item.Problem.ID, language),
		})
	}
	return view
}

// practiceSkills gives each concept with the rating, the solved count and
// the lessons that still lock it.
func practiceSkills(r *web.Request, userID int64) ([]PracticeSkillView, map[string]float64, error) {
	ratings, err := practice.Ratings(r, userID)
	if err != nil {
		return nil, nil, err
	}
	locked, err := practice.Locked(r, userID)
	if err != nil {
		return nil, nil, err
	}
	concepts, err := practice.Concepts(r)
	if err != nil {
		return nil, nil, err
	}
	solved, err := solvedByConcept(r, userID)
	if err != nil {
		return nil, nil, err
	}
	skills := make([]PracticeSkillView, len(concepts))
	for i, c := range concepts {
		rating, rated := ratings[c]
		if !rated {
			rating = models.StartRating
		}
		skills[i] = PracticeSkillView{
			Concept: c, Rating: rating, Rated: rated, Solved: solved[c],
			Locked: len(locked[c]) > 0, Lessons: lessonLinks(r, locked[c]),
		}
	}
	return skills, ratings, nil
}

// solvedByConcept counts the problems that the user passed in each concept.
func solvedByConcept(r *web.Request, userID int64) (map[string]int, error) {
	ids, err := model.Query[models.PracticeAttempt]().
		WhereEq("user_id", userID).
		WhereEq("passed", true).
		Distinct().
		Pluck[int64](r, "problem_id")
	if err != nil || len(ids) == 0 {
		return map[string]int{}, err
	}
	problems, err := model.Query[models.PracticeProblem]().WhereIn("id", ids).Get(r)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{}
	for _, p := range problems {
		for _, c := range p.Concepts.V {
			counts[c]++
		}
	}
	return counts, nil
}

// lessonLinks gives the title and the URL of each "course/lesson" ref. A
// ref that the content does not have keeps the ref as its title.
func lessonLinks(r *web.Request, refs []string) []PracticeLessonLink {
	links := []PracticeLessonLink{}
	store := services.From(r).Content
	for _, ref := range refs {
		course, id, _ := strings.Cut(ref, "/")
		link := PracticeLessonLink{Title: ref, URL: "/courses/" + course + "/lessons/" + id}
		if store != nil {
			if lesson, err := store.Lesson(course, id); err == nil {
				link.Title = lesson.Title
			}
		}
		links = append(links, link)
	}
	return links
}

// weakest gives the unlocked concept with the lowest rating. ok is false
// when all concepts are locked.
func weakest(skills []PracticeSkillView) (PracticeSkillView, bool) {
	var best PracticeSkillView
	ok := false
	for _, s := range skills {
		if !s.Locked && (!ok || s.Rating < best.Rating) {
			best, ok = s, true
		}
	}
	return best, ok
}

// PracticeHandler shows the practice home: today's queue, the role and the
// weakest concept.
type PracticeHandler struct{}

func NewPracticeHandler() *PracticeHandler {
	return &PracticeHandler{}
}

func (h *PracticeHandler) Index(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	language := practiceLanguage(r)
	skills, ratings, err := practiceSkills(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	queue, err := practice.Today(r, user.ID, language)
	if err != nil {
		return web.Fail(err)
	}

	props := inertia.Props{
		"language":    language,
		"languages":   practice.Languages,
		"role":        practice.Role(ratings),
		"queue":       queueView(queue, language),
		"unlocked":    len(skills) - countLocked(skills),
		"concepts":    len(skills),
		"weakest":     nil,
		"firstLesson": firstLockedLesson(skills),
		"features":    practiceFeatures(r),
	}
	if w, ok := weakest(skills); ok {
		props["weakest"] = w
	}
	head.Merge(r, head.Head{Title: "Practice"})
	return inertia.Render("Practice/Index", props)
}

func countLocked(skills []PracticeSkillView) int {
	n := 0
	for _, s := range skills {
		if s.Locked {
			n++
		}
	}
	return n
}

// firstLockedLesson is the first lesson that unlocks a concept, for the
// page that shows when all concepts are locked.
func firstLockedLesson(skills []PracticeSkillView) *PracticeLessonLink {
	for _, s := range skills {
		if len(s.Lessons) > 0 {
			return &s.Lessons[0]
		}
	}
	return nil
}

// PracticeSkillsHandler shows the skill map: all concepts with the rating
// of the current user.
type PracticeSkillsHandler struct{}

func NewPracticeSkillsHandler() *PracticeSkillsHandler {
	return &PracticeSkillsHandler{}
}

func (h *PracticeSkillsHandler) Index(r *web.Request) *web.Response {
	language := practiceLanguage(r)
	userID := models.CurrentUser(r).ID
	skills, ratings, err := practiceSkills(r, userID)
	if err != nil {
		return web.Fail(err)
	}
	picks, err := practice.NextN(r, userID, language, math.MaxInt)
	if err != nil {
		return web.Fail(err)
	}
	memories, err := practice.Memories(r, userID)
	if err != nil {
		return web.Fail(err)
	}
	reviews, err := practice.DueReviews(r, userID)
	if err != nil {
		return web.Fail(err)
	}
	for i := range skills {
		for _, p := range picks {
			if slices.Contains(p.Problem.Concepts.V, skills[i].Concept) {
				skills[i].Next = practiceProblemURL(p.Problem.ID, language)
				break
			}
		}
		if m, ok := memories[skills[i].Concept]; ok {
			skills[i].Memory = memoryView(m, skills[i].Concept, reviews.Due, language, date.Now(r))
		}
	}
	var weak any
	if w, ok := weakest(skills); ok {
		weak = w.Concept
	}
	head.Merge(r, head.Head{Title: "Skill map"})
	return inertia.Render("Practice/Skills", inertia.Props{
		"language": language,
		"role":     practice.Role(ratings),
		"skills":   skills,
		"weakest":  weak,
	})
}

// memoryView links the concept to its most overdue problem. A due problem
// that the daily limit keeps out has no link, and its review is tomorrow.
func memoryView(m practice.Memory, concept string, due []practice.Review, language string, now time.Time) *PracticeMemoryView {
	view := &PracticeMemoryView{Strength: m.Strength}
	for _, review := range due {
		if !slices.Contains(review.Problem.Concepts.V, concept) {
			continue
		}
		languages := append([]string{language}, practice.Languages...)
		if l := slices.IndexFunc(languages, review.Problem.Verified); l != -1 {
			view.Review = practiceProblemURL(review.Problem.ID, languages[l])
			return view
		}
	}
	days := models.StudyDayEnd(m.Due).Sub(models.StudyDayEnd(now)).Hours() / 24
	view.ReviewIn = max(int(math.Round(days)), 1)
	return view
}

// Generator states of the Generate page.
const (
	GeneratorReady         = "ready"
	GeneratorNotConfigured = "not_configured"
	GeneratorUnreachable   = "unreachable"
)

// generatorState tells if the generator can make a problem now. A set key
// is not enough: without Wi-Fi the provider host cannot be reached.
func generatorState(r *web.Request) string {
	llm := services.From(r).Generator
	switch {
	case !tutor.Ready(llm):
		return GeneratorNotConfigured
	case !tutor.Reachable(r, llm):
		return GeneratorUnreachable
	}
	return GeneratorReady
}

// PracticeGenerateHandler shows the page that asks for a new problem. The
// page shows an offline state while features.generate is false: when the
// LLM is not set up, or when its host cannot be reached.
type PracticeGenerateHandler struct{}

func NewPracticeGenerateHandler() *PracticeGenerateHandler {
	return &PracticeGenerateHandler{}
}

func (h *PracticeGenerateHandler) Show(r *web.Request) *web.Response {
	language := practiceLanguage(r)
	skills, _, err := practiceSkills(r, models.CurrentUser(r).ID)
	if err != nil {
		return web.Fail(err)
	}
	unlocked := []PracticeSkillView{}
	for _, s := range skills {
		if !s.Locked {
			unlocked = append(unlocked, s)
		}
	}
	state := generatorState(r)
	features := practiceFeatures(r)
	features.Generate = state == GeneratorReady
	head.Merge(r, head.Head{Title: "Generate a problem"})
	return inertia.Render("Practice/Generate", inertia.Props{
		"language":  language,
		"languages": practice.Languages,
		"concepts":  unlocked,
		"concept":   r.URL.Query().Get("concept"),
		"features":  features,
		"generator": state,
	})
}
