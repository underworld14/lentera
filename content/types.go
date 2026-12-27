package content

import "lentera/checkspec"

// Catalog is catalog.json.
type Catalog struct {
	GeneratedAt string          `json:"generatedAt"`
	Root        string          `json:"root"`
	Paths       []Path          `json:"paths"`
	Courses     []CourseSummary `json:"courses"`
}

// Path is a learning path. One course can be in many paths.
type Path struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Courses []string `json:"courses"`
}

// CourseSummary is one course in the catalog.
type CourseSummary struct {
	Slug                 string `json:"slug"`
	Title                string `json:"title"`
	Language             string `json:"language"`
	ChapterCount         int    `json:"chapterCount"`
	LessonCount          int    `json:"lessonCount"`
	QuizCount            int    `json:"quizCount"`
	ChallengeCount       int    `json:"challengeCount"`
	TestedChallengeCount int    `json:"testedChallengeCount"`
}

// Course is courses/<slug>/course.json.
type Course struct {
	Slug     string    `json:"slug"`
	Title    string    `json:"title"`
	Language string    `json:"language"`
	Source   *string   `json:"source"`
	Chapters []Chapter `json:"chapters"`
}

// Chapter lists its lesson ids in order.
type Chapter struct {
	Number  int      `json:"number"`
	Title   string   `json:"title"`
	Lessons []string `json:"lessons"`
}

// LessonIDs returns all lesson ids of the course in order.
func (c Course) LessonIDs() []string {
	var ids []string
	for _, ch := range c.Chapters {
		ids = append(ids, ch.Lessons...)
	}
	return ids
}

// Lesson kinds.
const (
	KindReading   = "reading"
	KindQuiz      = "quiz"
	KindChallenge = "challenge"
	KindProject   = "project"
	KindMixed     = "mixed"
)

// Lesson is courses/<slug>/lessons/<id>.json.
type Lesson struct {
	ID              string     `json:"id"`
	Course          string     `json:"course"`
	Chapter         int        `json:"chapter"`
	ChapterTitle    string     `json:"chapterTitle"`
	Number          int        `json:"number"`
	LessonInChapter int        `json:"lessonInChapter"`
	Title           string     `json:"title"`
	Source          *string    `json:"source"`
	Kind            string     `json:"kind"`
	Content         string     `json:"content"`
	Videos          []Video    `json:"videos"`
	Quiz            []Question `json:"quiz"`
	Challenge       *Challenge `json:"challenge,omitempty"`
}

// Video points to a media file, a URL, or both. File is nil when only the
// URL is known.
type Video struct {
	File  *string `json:"file"`
	URL   *string `json:"url"`
	Title string  `json:"title"`
}

// Question is one quiz question. Question and Options are raw text, not HTML.
type Question struct {
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	AnswerIndex int      `json:"answerIndex"`
}

// Challenge is the code part of a lesson.
type Challenge struct {
	Language        string        `json:"language"`
	Files           Files         `json:"files"`
	Run             Run           `json:"run"`
	ExpectedOutput  *string       `json:"expectedOutput"`
	ExpectedCommand *string       `json:"expectedCommand"`
	Notes           []string      `json:"notes"`
	WeakTest        bool          `json:"weakTest"`
	TruncatedTest   bool          `json:"truncatedTest"`
	ProjectDir      *string       `json:"projectDir"`
	ProjectFiles    []ProjectFile `json:"projectFiles"`
	CLIChecks       *string       `json:"cliChecks"`
}

// ReferenceMissing tells that no sandbox run can pass the challenge: the
// capture has no reference solution or its test file is cut. Project lessons
// have their solution in a folder or in their CLI checks, so they do not
// count. This is not the rule for completion. GradeOf is: it also looks at
// the CLI checks and at the sandbox.
func (c *Challenge) ReferenceMissing() bool {
	if c == nil || c.CLIChecks != nil || c.ProjectDir != nil {
		return false
	}
	return len(c.Files.Solution) == 0 || c.TruncatedTest
}

// Files holds the starter, solution and test files of a challenge.
type Files struct {
	Starter  []File `json:"starter"`
	Solution []File `json:"solution"`
	Tests    []File `json:"tests"`
}

// File is one source file.
type File struct {
	Name     string `json:"name"`
	Language string `json:"language"`
	Content  string `json:"content"`
}

// Run holds the commands that check a challenge.
type Run struct {
	Setup     []string `json:"setup"`
	Test      []string `json:"test"`
	Typecheck []string `json:"typecheck,omitempty"`
	Helpers   []Helper `json:"helpers,omitempty"`
	// Network tells that the code calls a public API, so the check runs in
	// the network sandbox behind the allowlist proxy (LEN-071).
	Network bool `json:"network,omitempty"`
}

// Helper is a file to copy into the work folder.
type Helper struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// ProjectFile is one file of a project solution folder.
type ProjectFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// SearchEntry is one row of index/search.json.
type SearchEntry struct {
	CourseSlug   string `json:"courseSlug"`
	LessonID     string `json:"lessonId"`
	Title        string `json:"title"`
	ChapterTitle string `json:"chapterTitle"`
	Kind         string `json:"kind"`
}

// CLIChecks is cli-checks/<slug>.json. The types come from the checkspec
// module, which the learner CLI also imports.
type CLIChecks = checkspec.File

// CLILesson holds the checks of one project lesson.
type CLILesson = checkspec.Lesson
