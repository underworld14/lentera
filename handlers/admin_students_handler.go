package handlers

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/services"
)

// AdminStudentsHandler is the admin's Students page: the list, adding a
// student, the progress page and the actions on one student. The routes
// run behind access.Admin.
type AdminStudentsHandler struct{}

func NewAdminStudentsHandler() *AdminStudentsHandler {
	return &AdminStudentsHandler{}
}

// Student statuses, in the order that the list shows them.
const (
	studentActive         = "active"
	studentMustChange     = "must_change_password"
	studentDisabled       = "disabled"
	duplicateEmailMessage = "This email is already used. Enter a different email."
)

// AdminStudentRow is one row of the Students list.
type AdminStudentRow struct {
	ID          int64      `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	Status      string     `json:"status"`
	LastActive  *time.Time `json:"lastActiveAt"`
	LessonsDone int        `json:"lessonsDone"`
	XP          int        `json:"xp"`
}

func studentStatus(u models.User) string {
	switch {
	case u.Disabled():
		return studentDisabled
	case u.MustChangePassword:
		return studentMustChange
	default:
		return studentActive
	}
}

// Index lists the students, newest first. The admin is not in the list.
func (h *AdminStudentsHandler) Index(r *web.Request) *web.Response {
	students, err := model.Query[models.User]().
		WhereEq("is_admin", false).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Get(r)
	if err != nil {
		return web.Fail(err)
	}

	type count struct {
		UserID int64
		N      int `db:"n"`
	}
	lessons, err := db.Table("lesson_progress").
		Select("user_id").SelectRaw("count(*) as n").
		WhereNotNull("completed_at").
		GroupBy("user_id").
		Get[count](r)
	if err != nil {
		return web.Fail(err)
	}
	xp, err := db.Table("xp_events").
		Select("user_id").SelectRaw("sum(xp) as n").
		GroupBy("user_id").
		Get[count](r)
	if err != nil {
		return web.Fail(err)
	}
	done := map[int64]int{}
	for _, c := range lessons {
		done[c.UserID] = c.N
	}
	total := map[int64]int{}
	for _, c := range xp {
		total[c.UserID] = c.N
	}

	rows := make([]AdminStudentRow, len(students))
	for i, s := range students {
		rows[i] = AdminStudentRow{
			ID: s.ID, Name: s.Name, Email: s.Email, Status: studentStatus(s),
			LastActive: s.LastActiveAt, LessonsDone: done[s.ID], XP: total[s.ID],
		}
	}

	head.Merge(r, head.Head{Title: "Students"})
	return inertia.Render("Admin/Students/Index", inertia.Props{"students": rows})
}

type AdminStudentForm struct {
	Name     string `json:"name"`
	Email    string `json:"email" transform:"lowercase"`
	Password string `json:"password"`
}

func (f *AdminStudentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.Email, rule.Required, rule.Email, rule.Max(255),
			rule.Message(model.Unique[models.User](), duplicateEmailMessage)),
		rule.Field(&f.Password, rule.Required, rule.Min(8), rule.Max(72), hash.Password),
	)
}

// Store adds a student with the temporary password from the form. The page
// shows the email and the password one time, from what the admin typed, so
// the password does not go into the session. The student must change it at
// the first sign-in.
func (h *AdminStudentsHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[AdminStudentForm]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	student := models.User{
		Name:               strings.TrimSpace(form.Name),
		Email:              form.Email,
		Password:           hashed,
		MustChangePassword: true,
	}
	if err := model.Create(r, &student); err != nil {
		if db.IsUniqueViolation(err) {
			return web.Invalid("email", duplicateEmailMessage)
		}
		return web.Fail(err)
	}
	return web.RedirectRoute("admin.students.index")
}

// findStudent finds the student of the route. The admin's own account, or
// any other admin, is not a student, so it gets 403: the admin cannot
// disable, reset or delete themselves here.
func findStudent(r *web.Request) (models.User, *web.Response) {
	id, err := strconv.ParseInt(r.PathValue("student"), 10, 64)
	if err != nil {
		return models.User{}, web.Abort(http.StatusNotFound)
	}
	student, err := model.Query[models.User]().Find(r, id)
	if db.IsNotFound(err) {
		return student, web.Abort(http.StatusNotFound)
	}
	if err != nil {
		return student, web.Fail(err)
	}
	if student.IsAdmin || student.ID == models.CurrentUser(r).ID {
		return student, web.Abort(http.StatusForbidden)
	}
	return student, nil
}

type AdminPasswordForm struct {
	Password string `json:"password"`
}

func (f *AdminPasswordForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Password, rule.Required, rule.Min(8), rule.Max(72), hash.Password),
	)
}

// ResetPassword sets a new temporary password. The new hash signs the
// student out everywhere, the CLI tokens are deleted, and the student must
// change the password at the next sign-in.
func (h *AdminStudentsHandler) ResetPassword(r *web.Request) *web.Response {
	student, resp := findStudent(r)
	if resp != nil {
		return resp
	}
	form, err := r.Validate[AdminPasswordForm]()
	if err != nil {
		return web.Fail(err)
	}
	hashed, err := hash.Make(r, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if _, err := model.Query[models.User]().WhereEq("id", student.ID).Update(r, db.Values{
		"password":             hashed,
		"must_change_password": true,
		"remember_token":       nil,
		"updated_at":           date.Now(r),
	}); err != nil {
		return web.Fail(err)
	}
	// The tokens from before the reset must not work again after the student
	// sets a new password.
	if _, err := model.Query[models.CLIToken]().WhereEq("user_id", student.ID).Delete(r); err != nil {
		return web.Fail(err)
	}
	// An emailed reset link from before must not undo the admin's reset.
	if err := cache.Forget(r, fmt.Sprintf("password_reset:web:%d", student.ID)); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "Password reset for "+student.Name+".")
	return web.Back()
}

// Disable keeps the student from signing in. Open sessions end at the next
// request (access.Active), and the CLI tokens stop working. All learning
// data stays.
func (h *AdminStudentsHandler) Disable(r *web.Request) *web.Response {
	return h.setDisabled(r, true)
}

// Enable lets a disabled student sign in again.
func (h *AdminStudentsHandler) Enable(r *web.Request) *web.Response {
	return h.setDisabled(r, false)
}

func (h *AdminStudentsHandler) setDisabled(r *web.Request, disabled bool) *web.Response {
	student, resp := findStudent(r)
	if resp != nil {
		return resp
	}
	values := db.Values{"disabled_at": nil, "updated_at": date.Now(r)}
	message := student.Name + " can sign in again."
	if disabled {
		values["disabled_at"] = date.Now(r)
		values["remember_token"] = nil
		message = student.Name + " is disabled."
	}
	if _, err := model.Query[models.User]().WhereEq("id", student.ID).Update(r, values); err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", message)
	return web.Back()
}

type AdminDeleteStudentForm struct {
	Email string `json:"email" transform:"lowercase"`
}

func (f *AdminDeleteStudentForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Email, rule.Required),
	)
}

// Destroy deletes the student and all learning data: every user table of
// the app has a foreign key with ON DELETE CASCADE. The conversation tables
// of Laravel AI have none, so the tutor chats go first. The admin types the student's email
// to confirm.
func (h *AdminStudentsHandler) Destroy(r *web.Request) *web.Response {
	student, resp := findStudent(r)
	if resp != nil {
		return resp
	}
	form, err := r.Validate[AdminDeleteStudentForm]()
	if err != nil {
		return web.Fail(err)
	}
	if strings.TrimSpace(form.Email) != strings.ToLower(student.Email) {
		return web.Invalid("email", "Type "+student.Email+" to confirm.")
	}
	err = db.Transaction(r, func(ctx context.Context) error {
		if err := models.DeleteTutorChats(ctx, student.ID); err != nil {
			return err
		}
		return model.Delete(ctx, &student)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", student.Name+" is deleted.")
	return web.RedirectRoute("admin.students.index")
}

// adminCourse is one started course on the progress page.
type adminCourse struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Done    int    `json:"done"`
	Lessons int    `json:"lessons"`
}

// adminActivity is one XP award on the progress page.
type adminActivity struct {
	Title       string    `json:"title"`
	CourseTitle string    `json:"courseTitle"`
	XP          int       `json:"xp"`
	At          time.Time `json:"at"`
}

// Show is the progress page of one student. It uses the same queries as
// the student's own home, with the student's id.
func (h *AdminStudentsHandler) Show(r *web.Request) *web.Response {
	student, resp := findStudent(r)
	if resp != nil {
		return resp
	}

	progress, err := models.DailyProgressFor(r, &student)
	if err != nil {
		return web.Fail(err)
	}
	activities, err := models.CourseActivities(r, student.ID)
	if err != nil {
		return web.Fail(err)
	}
	store := services.From(r).Content
	catalog, err := store.Catalog()
	if err != nil {
		return web.Fail(err)
	}

	titles := map[string]string{}
	courses := []adminCourse{}
	for _, c := range catalog.Courses {
		titles[c.Slug] = c.Title
		a, ok := activities[c.Slug]
		if !ok {
			continue
		}
		done := min(a.Done, c.LessonCount)
		courses = append(courses, adminCourse{Slug: c.Slug, Title: c.Title, Done: done, Lessons: c.LessonCount})
	}
	// The course that the student worked on last comes first.
	slices.SortStableFunc(courses, func(a, b adminCourse) int {
		return activities[b.Slug].LastAt.Compare(activities[a.Slug].LastAt)
	})

	// The same count as the Students list, so both pages agree.
	lessonsDone, err := model.Query[models.LessonProgress]().
		WhereEq("user_id", student.ID).
		WhereNotNull("completed_at").
		Count(r)
	if err != nil {
		return web.Fail(err)
	}

	events, err := model.Query[models.XPEvent]().
		WhereEq("user_id", student.ID).
		OrderByDesc("created_at").
		OrderByDesc("id").
		Limit(5).
		Get(r)
	if err != nil {
		return web.Fail(err)
	}
	recent := make([]adminActivity, len(events))
	for i, e := range events {
		slug, id, _ := strings.Cut(e.SourceKey, "/")
		title := id
		if lesson, err := store.Lesson(slug, id); err == nil {
			title = lesson.Title
		}
		recent[i] = adminActivity{Title: title, CourseTitle: cmp.Or(titles[slug], slug), XP: e.XP, At: e.CreatedAt}
	}

	head.Merge(r, head.Head{Title: student.Name})
	return inertia.Render("Admin/Students/Show", inertia.Props{
		"student": AdminStudentRow{
			ID: student.ID, Name: student.Name, Email: student.Email, Status: studentStatus(student),
			LastActive: student.LastActiveAt, LessonsDone: lessonsDone, XP: progress.TotalXP,
		},
		"streak":  progress.Streak,
		"courses": courses,
		"recent":  recent,
	})
}
