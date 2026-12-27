package feature_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.laravel.com/webtest"

	"app/database/factories"
	"app/models"
	"app/practice"
	"app/runner"
	"app/services"
	"app/tests"
	"app/tutor"
)

// New test file: the practice pages of LEN-057 had no tests.

func TestThePracticeHomeShowsTodaysQueue(t *testing.T) {
	client := tests.New(t)
	client.TravelTo(time.Date(2026, 12, 14, 9, 0, 0, 0, models.StudyZone))
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	easy := practiceProblem(t, client, "easy", 600, "basics")
	target := practiceProblem(t, client, "target", 850, "basics")
	practiceProblem(t, client, "hard", 1200, "basics")
	practiceProblem(t, client, "locked-loop", 853, "loops")

	as.Get("/practice?language=go").AssertOK().AssertInertia("Practice/Index").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("language", "go").
				Equals("role", "Beginner").
				Equals("queue.size", 5).Equals("queue.done", 0).
				Count("queue.items", 3).
				Equals("queue.items.0.title", "target").
				Equals("queue.items.0.review", false).
				Equals("queue.items.0.difficulty", "Medium").
				Equals("queue.items.1.title", "easy").
				Equals("queue.items.1.url", fmt.Sprintf("/practice/problems/%d?language=go", easy.ID)).
				Equals("concepts", 2).Equals("unlocked", 1).
				Equals("weakest.concept", "basics").
				Equals("firstLesson.url", "/courses/sample-go-basics/lessons/004-sum-a-slice").
				Equals("features.generate", false).Equals("features.flag", true).
				Etc()
		})

	practiceSubmit(t, as, target.ID, "solved")
	as.Get("/practice").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("language", "go").Equals("queue.done", 1).Count("queue.items", 2).
			Equals("role", "Junior").Etc()
	})

	// On a later day the done problem comes back first, as a review.
	client.TravelTo(time.Date(2027, 2, 14, 9, 0, 0, 0, models.StudyZone))
	as.Get("/practice").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("queue.done", 0).
			Equals("queue.items.0.title", "target").
			Equals("queue.items.0.review", true).Etc()
	})
}

func TestTheSkillMapShowsEachConcept(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	basic := practiceProblem(t, client, "basic", 600, "basics")
	practiceProblem(t, client, "loop", 853, "loops")

	practiceSubmit(t, as, basic.ID, "solved")
	as.Get("/practice/skills?language=go").AssertOK().AssertInertia("Practice/Skills").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("skills.0.concept", "basics").
				Equals("skills.0.solved", 1).
				Equals("skills.0.rated", true).
				Equals("skills.1.concept", "loops").
				Equals("skills.1.locked", true).
				Equals("skills.1.rated", false).
				Equals("skills.1.lessons.0.url", "/courses/sample-go-basics/lessons/004-sum-a-slice").
				Where("skills.1.lessons.0.title", func(title string) bool { return title != "sample-go-basics/004-sum-a-slice" }).
				Equals("weakest", "basics").
				Etc()
		})
}

// Not a case of TestTheSkillMapShowsEachConcept: this test moves the clock
// to the review day of the card.
func TestTheSkillMapFadesUntilTheReview(t *testing.T) {
	client := tests.New(t)
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, models.StudyZone)
	client.TravelTo(now)
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	basic := practiceProblem(t, client, "basic", 600, "basics")
	practiceProblem(t, client, "recursive", 853, "recursion")
	type memory struct {
		Strength float64 `json:"strength"`
		ReviewIn int     `json:"reviewIn"`
		Review   string  `json:"review"`
	}
	basics := func() (m *memory) {
		t.Helper()
		as.Get("/practice/skills?language=go").AssertOK().AssertProp("skills.0.concept", "basics").
			AssertInertiaMatches(func(props *webtest.JSON) {
				props.Where("skills.0.memory", func(v *memory) bool { m = v; return true }).
					Equals("skills.1.memory", nil).Etc()
			})
		return m
	}

	if m := basics(); m != nil {
		t.Fatalf("memory before the first attempt = %+v", m)
	}
	due := practiceSubmit(t, as, basic.ID, "solved").Practice.NextReview.In(models.StudyZone)
	fresh := basics()
	if fresh.Strength != 1 || fresh.Review != "" || fresh.ReviewIn < 1 {
		t.Fatalf("memory after the pass = %+v", fresh)
	}
	client.TravelTo(now.AddDate(0, 0, 1))
	fading := basics()
	if fading.Strength >= 1 || fading.ReviewIn != fresh.ReviewIn-1 {
		t.Fatalf("memory a day later = %+v, was %+v", fading, fresh)
	}
	// The review day starts at midnight in Jakarta.
	client.TravelTo(time.Date(due.Year(), due.Month(), due.Day(), 0, 1, 0, 0, models.StudyZone))
	last := basics()
	if last.Strength >= fading.Strength || last.ReviewIn != 0 || last.Review != fmt.Sprintf("/practice/problems/%d?language=go", basic.ID) {
		t.Fatalf("memory on the review day = %+v", last)
	}
	practiceSubmit(t, as, basic.ID, "solved")
	if m := basics(); m.Strength != 1 || m.Review != "" {
		t.Fatalf("memory after the review = %+v", m)
	}
	// A flagged problem does not count.
	if err := practice.Flag(client.Context(), user,basic.ID, "wrong"); err != nil {
		t.Fatal(err)
	}
	if m := basics(); m != nil {
		t.Fatalf("memory of a flagged problem = %+v", m)
	}
}

func TestThePracticeProblemPageShowsItsPlaceInTheQueue(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	easy := practiceProblem(t, client, "easy", 600, "basics")
	target := practiceProblem(t, client, "target", 850, "basics")
	other := practiceProblem(t, client, "locked-loop", 853, "loops")

	as.Get(fmt.Sprintf("/practice/problems/%d?language=go", target.ID)).AssertOK().
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("problem.title", "target").
				Equals("ratings.basics", 1000).
				Equals("queue.position", 1).Equals("queue.size", 5).
				Equals("nextUrl", fmt.Sprintf("/practice/problems/%d?language=go", easy.ID)).
				Equals("generated", false).
				Equals("features.explain", false).Equals("features.reviewAI", false).
				Etc()
		})

	// The last problem of the queue goes back to the practice home, and a
	// problem out of the queue goes to the first problem of the queue.
	as.Get(fmt.Sprintf("/practice/problems/%d", easy.ID)).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("queue.position", 2).Equals("nextUrl", "/practice").Etc()
		})
	as.Get(fmt.Sprintf("/practice/problems/%d", other.ID)).
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("queue", nil).
				Equals("nextUrl", fmt.Sprintf("/practice/problems/%d?language=go", target.ID)).Etc()
		})
}

func TestThePracticeLanguageStaysInTheSession(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.Get("/practice").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("language", "go").Etc() })
	as.Get("/practice?language=python").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("language", "python").Etc() })
	as.Get("/practice/skills").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("language", "python").Etc() })
	as.Get("/practice?language=rust").AssertInertiaMatches(func(props *webtest.JSON) { props.Equals("language", "python").Etc() })
}

func TestTheGeneratePageIsOfflineWithoutAnLLM(t *testing.T) {
	client := tests.New(t)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	practiceProblem(t, client, "basic", 600, "basics")
	practiceProblem(t, client, "loop", 853, "loops")

	as.Get("/practice/generate?concept=basics").AssertOK().AssertInertia("Practice/Generate").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("features.generate", false).
				Equals("generator", "not_configured").
				Count("concepts", 1).
				Equals("concepts.0.concept", "basics").
				Equals("concept", "basics").Etc()
		})

	// With an LLM, the page can generate, and the problem page can grade an
	// explanation.
	svc := services.From(client.Context())
	up := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(up.Close)
	svc.Generator = tutor.Config{BaseURL: up.URL, APIKey: "test", Model: "m"}
	svc.Tutor = svc.Generator
	as.Get("/practice/generate").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("features.generate", true).Equals("generator", "ready").Etc()
	})
	as.Get("/practice").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("features.generate", true).Equals("features.explain", true).Etc()
	})

	// With a key but no network (LEN-062), the provider host cannot be
	// reached, so the page is offline too.
	down := httptest.NewServer(http.NotFoundHandler())
	down.Close()
	svc.Generator = tutor.Config{BaseURL: down.URL, APIKey: "test", Model: "m"}
	as.Get("/practice/generate").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("features.generate", false).Equals("generator", "unreachable").Etc()
	})
}
