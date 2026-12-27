package handlers

import (
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/head"
	"go.laravel.com/inertia"
	"go.laravel.com/model"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"

	"app/models"
	"app/practice"
)

// Onboarding experience answers. A new coder starts at lesson 1. A coder
// takes the placement.
const (
	experienceNew   = "new"
	experienceCoder = "coder"
)

// DailyGoals are the daily XP goals that onboarding offers.
var DailyGoals = []int{20, models.DefaultDailyGoalXP, 100}

// OnboardingHandler shows the steps after sign-up: the name, the daily goal
// and the coding experience. It shows once, until the user finishes or
// skips it.
type OnboardingHandler struct{}

func NewOnboardingHandler() *OnboardingHandler {
	return &OnboardingHandler{}
}

type OnboardingForm struct {
	Name       string `json:"name"`
	DailyGoal  int    `json:"dailyGoal"`
	Experience string `json:"experience"`
	Language   string `json:"language"`
}

func (f *OnboardingForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Name, rule.Required, rule.Max(255)),
		rule.Field(&f.DailyGoal, rule.Required, rule.In(DailyGoals...)),
		rule.Field(&f.Experience, rule.Required, rule.In(experienceNew, experienceCoder)),
		rule.Field(&f.Language, rule.Required, rule.In(practice.Languages...)),
	)
}

func (h *OnboardingHandler) Show(r *web.Request) *web.Response {
	user := models.CurrentUser(r)
	if user.OnboardedAt != nil {
		return web.RedirectRoute("dashboard")
	}
	goal := user.DailyGoalXP
	if goal == 0 {
		goal = models.DefaultDailyGoalXP
	}
	head.Merge(r, head.Head{Title: "Welcome"})
	return inertia.Render("Onboarding/Start", inertia.Props{
		"name":          user.Name,
		"dailyGoal":     goal,
		"dailyGoals":    DailyGoals,
		"languages":     practice.Languages,
		"placementSize": practice.PlacementSize,
	})
}

// Store saves the name and the daily goal. A new coder is done and goes to
// the dashboard. A coder goes to the placement.
func (h *OnboardingHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[OnboardingForm]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	user.Name = strings.TrimSpace(form.Name)
	user.DailyGoalXP = form.DailyGoal
	if form.Experience == experienceNew {
		user.OnboardedAt = new(date.Now(r))
	}
	// Update only these columns: a full save could write back an old
	// password or disabled_at that the admin changed meanwhile.
	values := db.Values{"name": user.Name, "daily_goal_xp": user.DailyGoalXP, "updated_at": date.Now(r)}
	if user.OnboardedAt != nil {
		values["onboarded_at"] = *user.OnboardedAt
	}
	if _, err := model.Query[models.User]().WhereEq("id", user.ID).Update(r, values); err != nil {
		return web.Fail(err)
	}
	if form.Experience == experienceCoder {
		return web.RedirectRoute("onboarding.placement.show", "language", form.Language)
	}
	inertia.Flash(r, "toast", "You start as a Beginner. Lesson 1 is ready.")
	return web.RedirectRoute("dashboard")
}

// Destroy skips onboarding. The user keeps the name and the goal of sign-up.
func (h *OnboardingHandler) Destroy(r *web.Request) *web.Response {
	if err := finishOnboarding(r); err != nil {
		return web.Fail(err)
	}
	return web.RedirectRoute("dashboard")
}

func finishOnboarding(r *web.Request) error {
	user := models.CurrentUser(r)
	if user.OnboardedAt != nil {
		return nil
	}
	user.OnboardedAt = new(date.Now(r))
	_, err := model.Query[models.User]().WhereEq("id", user.ID).
		Update(r, db.Values{"onboarded_at": *user.OnboardedAt, "updated_at": date.Now(r)})
	return err
}

// OnboardingPlacementHandler shows the placement problems and sets the first
// concept ratings from the results.
type OnboardingPlacementHandler struct{}

func NewOnboardingPlacementHandler() *OnboardingPlacementHandler {
	return &OnboardingPlacementHandler{}
}

func (h *OnboardingPlacementHandler) Show(r *web.Request) *web.Response {
	if models.CurrentUser(r).OnboardedAt != nil {
		return web.RedirectRoute("dashboard")
	}
	query, err := r.Query[PracticeLanguageQuery]()
	if err != nil {
		query.Language = practice.Languages[0]
	}
	problems, err := practice.PlacementProblems(r, query.Language)
	if err != nil {
		return web.Fail(err)
	}
	views := make([]PracticeProblemView, len(problems))
	for i, p := range problems {
		views[i] = practiceProblemView(p)
	}
	head.Merge(r, head.Head{Title: "Placement"})
	return inertia.Render("Onboarding/Placement", inertia.Props{
		"language": query.Language,
		"problems": views,
	})
}

// PlacementForm holds the result of each placement problem. A problem with
// a passed run of the user passed. A problem that the user tried and did
// not pass failed. A skipped problem tells nothing, so it is left out.
type PlacementForm struct {
	Results []PlacementResultForm `json:"results"`
}

type PlacementResultForm struct {
	ProblemID int64 `json:"problemId"`
	RunID     int64 `json:"runId"`
	Skipped   bool  `json:"skipped"`
}

func (f *PlacementForm) Rules() validation.Rules {
	return validation.For(f,
		rule.Field(&f.Results, rule.Max(practice.PlacementSize)),
	)
}

func (h *OnboardingPlacementHandler) Store(r *web.Request) *web.Response {
	form, err := r.Validate[PlacementForm]()
	if err != nil {
		return web.Fail(err)
	}
	user := models.CurrentUser(r)
	if user.OnboardedAt != nil {
		return web.RedirectRoute("dashboard")
	}
	var results []practice.PlacementResult
	for _, res := range form.Results {
		if res.Skipped {
			continue
		}
		passed, err := placementPassed(r, user.ID, res)
		if err != nil {
			return web.Fail(err)
		}
		results = append(results, practice.PlacementResult{ProblemID: res.ProblemID, Passed: passed})
	}
	if err := practice.Place(r, user.ID, results); err != nil {
		return web.Fail(err)
	}
	if err := finishOnboarding(r); err != nil {
		return web.Fail(err)
	}
	ratings, err := practice.Ratings(r, user.ID)
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", "You start as a "+practice.Role(ratings)+".")
	return web.RedirectRoute("practice.index")
}

// placementPassed checks the run of a placement result: the run must be a
// passed run of the user for that problem.
func placementPassed(r *web.Request, userID int64, res PlacementResultForm) (bool, error) {
	if res.RunID == 0 {
		return false, nil
	}
	return model.Query[models.Run]().
		WhereEq("id", res.RunID).
		WhereEq("user_id", userID).
		WhereEq("problem_id", res.ProblemID).
		WhereEq("status", models.RunPassed).
		Exists(r)
}
