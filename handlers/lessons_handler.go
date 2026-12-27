package handlers

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/content"
	"app/models"
	"app/runner"
	"app/services"

	"lentera/checkspec"
)

type LessonsHandler struct{}

func NewLessonsHandler() *LessonsHandler {
	return &LessonsHandler{}
}

type lessonLink struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

type quizQuestion struct {
	Question string   `json:"question"`
	Options  []string `json:"options"`
}

// lessonVideo is one video of a lesson. Source is "file" for a file in
// MEDIA_DIR, "drive" for the Drive preview player, "link" for a video that
// has only an https url and "missing" when none of these exists. Src is
// empty for a missing video.
type lessonVideo struct {
	Title  string `json:"title"`
	Source string `json:"source"`
	Src    string `json:"src"`
}

// Show shows one lesson with its text, its videos and the links to the
// lessons before and after it. A lesson with quiz questions opens the quiz
// page. The answer indexes stay on the server.
func (h *LessonsHandler) Show(r *web.Request) *web.Response {
	svc := services.From(r)
	course, err := svc.Content.Course(r.PathValue("course"))
	if errors.Is(err, content.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}
	ids := course.LessonIDs()
	index := slices.Index(ids, r.PathValue("lesson"))
	if index < 0 {
		return web.Abort(http.StatusNotFound)
	}
	lesson, err := svc.Content.Lesson(course.Slug, ids[index])
	if errors.Is(err, content.ErrNotFound) {
		return web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return web.Fail(err)
	}

	html, err := svc.Markdown.HTML(lesson.Content)
	if err != nil {
		return web.Fail(err)
	}
	done, err := models.CompletedLessons(r, models.CurrentUser(r).ID, course.Slug)
	if err != nil {
		return web.Fail(err)
	}
	entries, err := svc.Content.Search()
	if err != nil {
		return web.Fail(err)
	}
	chapters, _ := courseOutline(course, entries, done)
	chapter := chapterOf(chapters, lesson.ID)

	checks, err := svc.Content.LessonChecks(course.Slug, lesson.ID)
	if err != nil {
		return web.Fail(err)
	}
	sandbox := runner.Checkable(lesson.Challenge)
	grade := content.GradeOf(lesson.Challenge, checks, sandbox)

	head.Merge(r, head.Head{Title: lesson.Title})
	page := "Lessons/Read"
	questions := make([]quizQuestion, 0, len(lesson.Quiz))
	for _, q := range lesson.Quiz {
		questions = append(questions, quizQuestion{Question: q.Question, Options: q.Options})
	}
	if len(questions) > 0 {
		page = "Lessons/Quiz"
	}
	props := inertia.Props{
		"course": inertia.Props{"slug": course.Slug, "title": course.Title},
		"lesson": inertia.Props{
			"id":               lesson.ID,
			"title":            lesson.Title,
			"kind":             lesson.Kind,
			"chapterTitle":     lesson.ChapterTitle,
			"html":             string(html),
			"done":             done[lesson.ID],
			"needsPass":        grade == content.CanPass,
			"referenceMissing": lesson.Challenge.ReferenceMissing(),
		},
		"videos":    lessonVideos(r, svc, lesson.Videos),
		"questions": questions,
		"chapter":   chapter,
		"previous":  h.link(svc.Content, course.Slug, ids, index-1),
		"next":      h.link(svc.Content, course.Slug, ids, index+1),
	}
	switch {
	case sandbox:
		challenge, err := challengeProps(r, models.CurrentUser(r).ID, lesson)
		if err != nil {
			return web.Fail(err)
		}
		page = "Lessons/Challenge"
		props["challenge"] = challenge
	case checks != nil && len(checks.Steps) > 0:
		check, err := projectCheck(r, models.CurrentUser(r).ID, course.Slug, *checks)
		if err != nil {
			return web.Fail(err)
		}
		page = "Lessons/Project"
		props["check"] = check
	}
	return inertia.Render(page, props)
}

type editorFile struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	Content  string `json:"content"`
}

type challengeView struct {
	Language string       `json:"language"`
	Starter  []editorFile `json:"starter"`
	// Files are the files of the latest run, or the starter files. The
	// page keeps the work of the learner after a reload.
	Files          []editorFile `json:"files"`
	Tests          []editorFile `json:"tests"`
	ExpectedOutput *string      `json:"expectedOutput"`
	Latest         *RunState    `json:"latest"`
	// HasSolution shows the Solution button. SawSolution is true after the
	// learner opened it, so the page does not ask again.
	HasSolution bool `json:"hasSolution"`
	SawSolution bool `json:"sawSolution"`
}

// challengeProps returns the editor files of a challenge lesson and the
// latest run of the user. The solution files stay on the server.
func challengeProps(ctx context.Context, userID int64, lesson content.Lesson) (challengeView, error) {
	ch := lesson.Challenge
	language := func(f content.File) string { return or(f.Language, ch.Language) }
	out := challengeView{Language: ch.Language, Starter: []editorFile{}, Tests: []editorFile{}}
	for _, f := range ch.Files.Starter {
		out.Starter = append(out.Starter, editorFile{Name: f.Name, Language: language(f), Content: f.Content})
	}
	for _, f := range ch.Files.Tests {
		out.Tests = append(out.Tests, editorFile{Name: f.Name, Language: language(f), Content: f.Content})
	}
	if len(ch.Run.Test) == 0 {
		out.ExpectedOutput = ch.ExpectedOutput
	}
	out.Files = out.Starter
	out.HasSolution = len(ch.Files.Solution) > 0
	if out.HasSolution {
		saw, err := models.SawSolution(ctx, userID, lesson.Course, lesson.ID)
		if err != nil {
			return out, err
		}
		out.SawSolution = saw
	}

	latest, err := model.Query[models.Run]().
		WhereEq("user_id", userID).
		WhereEq("course_slug", lesson.Course).
		WhereEq("lesson_id", lesson.ID).
		OrderByDesc("id").
		First(ctx)
	if db.IsNotFound(err) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	state := RunStateOf(latest)
	out.Latest = &state
	saved := map[string]string{}
	for _, f := range latest.Files.V {
		saved[f.Name] = f.Content
	}
	out.Files = make([]editorFile, 0, len(out.Starter))
	for _, f := range out.Starter {
		if c, ok := saved[f.Name]; ok {
			f.Content = c
		}
		out.Files = append(out.Files, f)
	}
	return out, nil
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// exampleBaseURL fills the --base-url flag when a lesson sends requests to
// a relative URL and gives no base URL.
const exampleBaseURL = "http://localhost:8080"

type checkStep struct {
	Title   string `json:"title"`
	Kind    string `json:"kind"`
	Command string `json:"command"`
}

// manualItem is a step that the CLI cannot run. The learner ticks it on the
// page. It does not block completion.
type manualItem struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
}

type checkResult struct {
	Passed    bool                   `json:"passed"`
	CreatedAt time.Time              `json:"createdAt"`
	Steps     []checkspec.StepResult `json:"steps"`
}

type projectCheckProps struct {
	Command string       `json:"command"`
	Server  string       `json:"server"`
	Needs   []string     `json:"needs"`
	Steps   []checkStep  `json:"steps"`
	Manual  []manualItem `json:"manual"`
	Latest  *checkResult `json:"latest"`
}

// projectCheck returns the CLI command, the runnable steps, the manual items
// and the latest CLI result of a lesson with CLI checks. A lesson with only
// manual items has no command and no result.
func projectCheck(ctx context.Context, userID int64, courseSlug string, lesson checkspec.Lesson) (*projectCheckProps, error) {
	check := &projectCheckProps{Needs: lesson.Needs, Steps: []checkStep{}, Manual: []manualItem{}}
	if check.Needs == nil {
		check.Needs = []string{}
	}
	for _, step := range lesson.ManualSteps() {
		check.Manual = append(check.Manual, manualItem{Kind: string(step.Kind), Text: step.Label()})
	}
	runnable := lesson.RunnableSteps()
	if len(runnable) == 0 {
		return check, nil
	}

	check.Command = "lentera check " + courseSlug + "/" + lesson.LessonID
	switch {
	case lesson.BaseURL != nil && *lesson.BaseURL != "":
		check.Server = *lesson.BaseURL
	case lesson.NeedsBaseURL():
		check.Server = exampleBaseURL
		check.Command += " --base-url " + exampleBaseURL
	}
	for _, step := range runnable {
		command := step.Command
		if step.Kind == checkspec.KindHTTP {
			command = step.Request()
		}
		check.Steps = append(check.Steps, checkStep{Title: step.Label(), Kind: string(step.Kind), Command: command})
	}

	latest, err := model.Query[models.CLICheckResult]().
		WhereEq("user_id", userID).
		WhereEq("course_slug", courseSlug).
		WhereEq("lesson_id", lesson.LessonID).
		OrderByDesc("id").
		First(ctx)
	if db.IsNotFound(err) {
		return check, nil
	}
	if err != nil {
		return nil, err
	}
	check.Latest = &checkResult{Passed: latest.Passed, CreatedAt: latest.CreatedAt, Steps: latest.Steps.V}
	return check, nil
}

// chapterOf returns the chapter that holds a lesson, for the lesson menu in
// the header.
func chapterOf(chapters []courseChapter, lessonID string) *courseChapter {
	for i := range chapters {
		if slices.ContainsFunc(chapters[i].Lessons, func(l courseLesson) bool { return l.ID == lessonID }) {
			return &chapters[i]
		}
	}
	return nil
}

// link returns the id and title of the lesson at index i, or nil when i is
// outside the course.
func (h *LessonsHandler) link(store *content.Store, courseSlug string, ids []string, i int) *lessonLink {
	if i < 0 || i >= len(ids) {
		return nil
	}
	title := ids[i]
	if l, err := store.Lesson(courseSlug, ids[i]); err == nil {
		title = l.Title
	}
	return &lessonLink{ID: ids[i], Title: title}
}

// lessonVideos finds a source for each video file. A file in MEDIA_DIR
// comes first. Then the Drive file from video-map.json. A video with no
// file uses its url, as docs/content-schema.md says. A video with a bad
// path is left out.
// videoNames gives the media paths to try for a video file of the content:
// the decoded path first, then the path as written. Some captured file names
// hold a literal "%20" (Compiled%20vs%20Interpreted...mp4).
func videoNames(file string) []string {
	var names []string
	if clean, err := content.MediaPath(file); err == nil {
		names = append(names, clean)
	}
	if raw, err := content.CleanMediaPath(file); err == nil && !slices.Contains(names, raw) {
		names = append(names, raw)
	}
	return names
}

func firstMediaFile(dir string, names []string) (string, bool) {
	for _, name := range names {
		if mediaFileExists(dir, name) {
			return name, true
		}
	}
	return "", false
}

func driveID(drive map[string]string, names []string) (string, bool) {
	for _, name := range names {
		if id, ok := drive[path.Base(name)]; ok {
			return id, true
		}
	}
	return "", false
}

func lessonVideos(ctx context.Context, svc *services.Services, videos []content.Video) []lessonVideo {
	out := []lessonVideo{}
	var drive map[string]string
	for _, v := range videos {
		if v.File == nil {
			if v.URL != nil && isHTTPS(*v.URL) {
				out = append(out, lessonVideo{Title: v.Title, Source: "link", Src: *v.URL})
			} else {
				out = append(out, lessonVideo{Title: v.Title, Source: "missing"})
			}
			continue
		}
		names := videoNames(*v.File)
		if len(names) == 0 {
			continue
		}
		if name, ok := firstMediaFile(svc.MediaDir, names); ok {
			out = append(out, lessonVideo{Title: v.Title, Source: "file", Src: (&url.URL{Path: "/media/" + name}).EscapedPath()})
			continue
		}
		if drive == nil {
			drive = content.ReadVideoMap(ctx, svc.VideoMap)
		}
		if id, ok := driveID(drive, names); ok {
			out = append(out, lessonVideo{Title: v.Title, Source: "drive", Src: content.DrivePreviewURL(id)})
			continue
		}
		out = append(out, lessonVideo{Title: v.Title, Source: "missing"})
	}
	return out
}

func mediaFileExists(dir, rel string) bool {
	if dir == "" || !content.IsOfflineMedia(rel) {
		return false
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return false
	}
	defer root.Close()
	info, err := root.Stat(rel)
	return err == nil && info.Mode().IsRegular()
}

// isHTTPS accepts only an absolute https URL with a host, so a link from
// the content cannot run a script.
func isHTTPS(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Host != ""
}
