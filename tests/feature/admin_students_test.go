package feature_test

import (
	"net/url"
	"strconv"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/hash"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/tests"
)

// completeLessons gives a user done lessons and their XP in the sample
// course of the fixtures.
func completeLessons(t *testing.T, client *laraveltest.Client, userID int64, lessons map[string]string) {
	t.Helper()
	for id, kind := range lessons {
		if _, err := models.CompleteLesson(client.Context(), userID, "sample-go-basics", id); err != nil {
			t.Fatal(err)
		}
		if _, err := models.AddLessonXP(client.Context(), userID, "sample-go-basics", id, kind); err != nil {
			t.Fatal(err)
		}
	}
}

func studentPath(id int64, rest string) string {
	return "/admin/students/" + strconv.FormatInt(id, 10) + rest
}

// LEN-087: the list shows the students, not the admin, with status and
// progress. A student gets 403.
func TestAdminListsStudents(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	as := client.ActingAs(&admin)

	as.Get("/admin/students").AssertOK().
		AssertInertia("Admin/Students/Index").
		AssertTitle("Students · Lentera").
		AssertProp("students", []any{})

	active := client.Create(factories.User)
	completeLessons(t, client, active.ID, map[string]string{"001-welcome": "reading", "002-variables-quiz": "quiz"})
	client.Create(factories.User.State(factories.MustChangePassword))
	client.Create(factories.User.State(factories.Disabled))

	res := as.Get("/admin/students").AssertOK()
	rows := res.Prop[[]map[string]any]("students")
	if len(rows) != 3 {
		t.Fatalf("the list has 3 students and not the admin, got %d", len(rows))
	}
	statuses := map[string]bool{}
	for _, row := range rows {
		statuses[row["status"].(string)] = true
		if row["email"] == admin.Email {
			t.Fatal("the admin is not in the list")
		}
		if int64(row["id"].(float64)) == active.ID {
			if row["lessonsDone"].(float64) != 2 || row["xp"].(float64) != float64(models.LessonXP("reading")+models.LessonXP("quiz")) {
				t.Fatalf("row of the active student = %v", row)
			}
		}
		if _, ok := row["password"]; ok {
			t.Fatal("rows have no password")
		}
	}
	for _, s := range []string{"active", "must_change_password", "disabled"} {
		if !statuses[s] {
			t.Errorf("no student with status %q in %v", s, rows)
		}
	}

	student := client.Create(factories.User)
	client.ActingAs(&student).Get("/admin/students").AssertForbidden()
	client.ActingAs(&student).Post("/admin/students", url.Values{
		"name": {"X"}, "email": {"x@example.com"}, "password": {"temporary-1"},
	}).AssertForbidden()
	client.AssertDatabaseMissing("users", db.Values{"email": "x@example.com"})
}

// LEN-087: adding a student checks the form and a used email. The new
// student must change the temporary password.
func TestAdminAddsStudents(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	as := client.ActingAs(&admin).From("/admin/students")

	as.Post("/admin/students", url.Values{
		"name": {""}, "email": {"not-an-email"}, "password": {"short"},
	}).AssertInvalid("name", "email", "password")

	as.Post("/admin/students", url.Values{
		"name": {"Rina Putri"}, "email": {admin.Email}, "password": {"temporary-1"},
	}).AssertInvalidMessage("email", "This email is already used. Enter a different email.")

	as.Post("/admin/students", url.Values{
		"name": {" Rina Putri "}, "email": {"Rina@Example.com"}, "password": {"temporary-1"},
	}).AssertRedirect("/admin/students")

	rina, err := model.Query[models.User]().WhereEq("email", "rina@example.com").First(client.Context())
	if err != nil {
		t.Fatal(err)
	}
	if rina.Name != "Rina Putri" || rina.IsAdmin || !rina.MustChangePassword || rina.OnboardedAt != nil || !hash.Check("temporary-1", rina.Password) {
		t.Fatalf("new student = %+v", rina)
	}

	as.Post("/admin/students", url.Values{
		"name": {"Rina Lagi"}, "email": {"rina@example.com"}, "password": {"temporary-1"},
	}).AssertInvalidMessage("email", "This email is already used.")

	client.Post("/logout", nil)
	client.Post("/login", url.Values{"email": {"rina@example.com"}, "password": {"temporary-1"}}).AssertAuthenticated()
	client.Get("/dashboard").AssertRedirect("/password/new")
}

// LEN-088: reset sets a new temporary password, signs the student out and
// asks for a new password at the next sign-in.
func TestAdminResetsAStudentPassword(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	student := client.Create(factories.User)

	client.Post("/login", url.Values{"email": {student.Email}, "password": {"password"}}).AssertAuthenticated()
	client.Get("/dashboard").AssertOK()

	client.ActingAs(&admin).From("/admin/students").
		Put(studentPath(student.ID, "/password"), url.Values{"password": {"short"}}).AssertInvalid("password")
	client.ActingAs(&admin).From("/admin/students").
		Put(studentPath(student.ID, "/password"), url.Values{"password": {"reset-pass-9"}}).
		AssertRedirect("/admin/students")

	got, err := model.Query[models.User]().Find(client.Context(), student.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.MustChangePassword || !hash.Check("reset-pass-9", got.Password) {
		t.Fatalf("after reset = %+v", got)
	}
	client.Get("/dashboard").AssertRedirect("/login")

	client.Post("/login", url.Values{"email": {student.Email}, "password": {"reset-pass-9"}}).AssertAuthenticated()
	client.Get("/dashboard").AssertRedirect("/password/new")
}

// LEN-088: disable keeps the data and blocks sign-in. Enable lets the
// student in again.
func TestAdminDisablesAndEnablesAStudent(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	student := client.Create(factories.User)
	completeLessons(t, client, student.ID, map[string]string{"001-welcome": "reading"})
	as := client.ActingAs(&admin).From("/admin/students")

	as.Post(studentPath(student.ID, "/disable"), nil).AssertRedirect("/admin/students")
	as.Get("/admin/students").AssertProp("students.0.status", "disabled").AssertProp("students.0.lessonsDone", 1)
	client.Post("/login", url.Values{"email": {student.Email}, "password": {"password"}}).
		AssertInvalidMessage("credentials", "disabled").AssertGuest()

	as.Post(studentPath(student.ID, "/enable"), nil).AssertRedirect("/admin/students")
	as.Get("/admin/students").AssertProp("students.0.status", "active")
	client.Post("/login", url.Values{"email": {student.Email}, "password": {"password"}}).AssertAuthenticated()
}

// LEN-088: delete needs the student's email, and it removes the account and
// all learning data.
func TestAdminDeletesAStudentAndTheirData(t *testing.T) {
	client := tests.New(t)
	tests.FakeAI(client)
	admin := client.Create(factories.User.State(factories.Admin))
	student := client.Create(factories.User)
	other := client.Create(factories.User)
	ctx := client.Context()
	for _, u := range []models.User{student, other} {
		completeLessons(t, client, u.ID, map[string]string{"001-welcome": "reading"})
		if _, err := models.CreateCLIToken(ctx, u.ID, "laptop"); err != nil {
			t.Fatal(err)
		}
		client.ActingAs(&u).PostJSON("/tutor/answers", inLesson("Hi")).AssertOK()
	}
	as := client.ActingAs(&admin).From(studentPath(student.ID, ""))

	as.DeleteJSON(studentPath(student.ID, ""), map[string]string{"email": "wrong@example.com"}).AssertInvalid("email")
	client.AssertDatabaseHas("users", db.Values{"id": student.ID})

	as.DeleteJSON(studentPath(student.ID, ""), map[string]string{"email": student.Email}).AssertRedirect("/admin/students")
	client.AssertDatabaseMissing("users", db.Values{"id": student.ID})
	for _, table := range []string{"lesson_progress", "xp_events", "cli_tokens", "tutor_usage", "tutor_chats", "agent_conversations", "agent_conversation_messages"} {
		client.AssertDatabaseMissing(table, db.Values{"user_id": student.ID})
		client.AssertDatabaseHas(table, db.Values{"user_id": other.ID})
	}
	as.Get(studentPath(student.ID, "")).AssertNotFound()
}

// LEN-088: the admin cannot reset, disable or delete their own account
// here.
func TestAdminCannotChangeTheirOwnAccount(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	as := client.ActingAs(&admin).From("/admin/students")

	as.Get(studentPath(admin.ID, "")).AssertForbidden()
	as.Post(studentPath(admin.ID, "/disable"), nil).AssertForbidden()
	as.Post(studentPath(admin.ID, "/enable"), nil).AssertForbidden()
	as.Put(studentPath(admin.ID, "/password"), url.Values{"password": {"temporary-1"}}).AssertForbidden()
	as.DeleteJSON(studentPath(admin.ID, ""), map[string]string{"email": admin.Email}).AssertForbidden()
	as.Get("/admin/students/nope").AssertNotFound()

	// Another admin is not a student either.
	other := client.Create(factories.User.State(factories.Admin))
	as.Get(studentPath(other.ID, "")).AssertForbidden()
	as.Put(studentPath(other.ID, "/password"), url.Values{"password": {"temporary-1"}}).AssertForbidden()
	as.Post(studentPath(other.ID, "/disable"), nil).AssertForbidden()
	as.Post(studentPath(other.ID, "/enable"), nil).AssertForbidden()
	as.DeleteJSON(studentPath(other.ID, ""), map[string]string{"email": other.Email}).AssertForbidden()

	for _, id := range []int64{admin.ID, other.ID} {
		got, err := model.Query[models.User]().Find(client.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Disabled() || got.MustChangePassword {
			t.Fatalf("admin = %+v", got)
		}
	}
}

// LEN-089: the progress page shows the student's numbers. A student gets
// 403, also for their own page.
func TestAdminSeesAStudentProgress(t *testing.T) {
	client := tests.New(t)
	admin := client.Create(factories.User.State(factories.Admin))
	student := client.Create(factories.User)
	completeLessons(t, client, student.ID, map[string]string{"001-welcome": "reading", "002-variables-quiz": "quiz"})
	other := client.Create(factories.User)
	completeLessons(t, client, other.ID, map[string]string{"001-welcome": "reading"})

	client.ActingAs(&admin).Get(studentPath(student.ID, "")).AssertOK().
		AssertInertia("Admin/Students/Show").
		AssertProp("student.name", student.Name).
		AssertProp("student.lessonsDone", 2).
		AssertProp("student.xp", models.LessonXP("reading")+models.LessonXP("quiz")).
		AssertProp("streak", 1).
		AssertProp("courses.0.slug", "sample-go-basics").
		AssertProp("courses.0.done", 2).
		AssertProp("courses.0.lessons", 6).
		AssertInertiaMatches(func(p *webtest.JSON) { p.Count("recent", 2).Etc() })

	client.ActingAs(&student).Get(studentPath(student.ID, "")).AssertForbidden()
	client.ActingAs(&other).Get(studentPath(student.ID, "")).AssertForbidden()
}
