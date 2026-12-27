package feature_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/model"
	"go.laravel.com/webtest"

	"app/database/factories"
	"app/jobs"
	"app/models"
	"app/runner"
	"app/services"
	"app/tests"
	"app/tutor"
)

// New test file: the generator, flag, Review AI and explanation routes of
// LEN-056, LEN-058 and LEN-059 are new.

// ageCases are the cases of the isAdult problem: age, expected, description.
var ageCases = []struct {
	age  int
	want bool
	name string
}{
	{5, false, "child"}, {17, false, "teen"}, {18, true, "exactly eighteen"}, {30, true, "adult"}, {0, false, "baby"},
}

// adultRef has four mutable sites that the tests kill (the comparison, both
// numbers and the +), so it gives the three killed mutants that a problem needs.
const adultRef = "package practice\n\nfunc IsAdult(age int) bool {\n\treturn age >= 17 + 1\n}\n"

// ageDraft is a generator reply for isAdult with the given ages.
func ageDraft(title, property, reference string, ages ...int) string {
	type c struct {
		Description string          `json:"description"`
		Input       json.RawMessage `json:"input"`
		Expected    bool            `json:"expected"`
	}
	var cases []c
	for _, a := range ages {
		cases = append(cases, c{Description: fmt.Sprintf("age %d", a), Input: json.RawMessage(fmt.Sprintf(`{"age": %d}`, a)), Expected: a >= 18})
	}
	for i := range cases {
		for _, k := range ageCases {
			if strconv.Itoa(k.age) == strings.TrimPrefix(cases[i].Description, "age ") {
				cases[i].Description = k.name
			}
		}
	}
	b, _ := json.Marshal(map[string]any{
		"title": title, "statement": "Tell if a person can join the club.", "property": property,
		"cases": cases, "reference": reference,
	})
	return string(b)
}

var (
	ageReturn = regexp.MustCompile(`return age (>=|>|<=|<|==|!=) (\d+)(?: ([+-]) (\d+))?`)
	ageCase   = regexp.MustCompile(`\{"([^"]+)", (-?\d+), (true|false)\}`)
)

// ageSandbox acts as the sandbox for isAdult: it reads the comparison in
// the code and the cases in the generated test file, and fails the cases
// whose result differs. statuses gets the
// status of the generation at each sandbox run.
func ageSandbox(client *laraveltest.Client, statuses *[]string) *runner.Fake {
	return &runner.Fake{Func: func(job runner.Job) (runner.Result, error) {
		if statuses != nil {
			g, _ := model.Query[models.PracticeGeneration]().OrderByDesc("id").First(client.Context())
			*statuses = append(*statuses, g.Status)
		}
		var code string
		var cases [][]string
		for _, f := range job.Files {
			switch f.Name {
			case "solution.go":
				code = f.Content
			case "solution_test.go":
				cases = ageCase.FindAllStringSubmatch(f.Content, -1)
			}
		}
		test := func(age int) bool { return false }
		if m := ageReturn.FindStringSubmatch(code); m != nil {
			n, _ := strconv.Atoi(m[2])
			if m[3] != "" {
				extra, _ := strconv.Atoi(m[4])
				if m[3] == "-" {
					extra = -extra
				}
				n += extra
			}
			test = func(age int) bool {
				switch m[1] {
				case ">=":
					return age >= n
				case ">":
					return age > n
				case "<=":
					return age <= n
				case "<":
					return age < n
				case "==":
					return age == n
				}
				return age != n
			}
		} else if !strings.Contains(code, "return false") {
			return runner.Result{ExitCode: 1, Output: "# practice\n./solution.go: syntax error\nFAIL\tpractice [build failed]"}, nil
		}
		var out strings.Builder
		for _, c := range cases {
			age, _ := strconv.Atoi(c[2])
			if test(age) != (c[3] == "true") {
				fmt.Fprintf(&out, "    --- FAIL: TestIsAdult/%s (0.00s)\n", strings.ReplaceAll(c[1], " ", "_"))
			}
		}
		if out.Len() == 0 {
			return runner.Result{Output: "ok  \tpractice\t0.01s"}, nil
		}
		return runner.Result{ExitCode: 1, Output: "--- FAIL: TestIsAdult (0.00s)\n" + out.String() + "FAIL"}, nil
	}}
}

type generationState struct {
	ID        int64   `json:"id"`
	Status    string  `json:"status"`
	Concept   string  `json:"concept"`
	Language  string  `json:"language"`
	ProblemID *int64  `json:"problemId"`
	Reason    *string `json:"reason"`
}

// generate asks for one problem with the reply of the fake LLM and gives
// the generation after the job.
func generate(t *testing.T, client *laraveltest.Client, as *laraveltest.Client, llm *aitest.Fake, reply aitest.Reply) generationState {
	t.Helper()
	llm.For(tutor.AgentGenerator, reply)
	started := as.PostJSON("/practice/generations", map[string]string{"concept": "basics", "language": "go"}).
		AssertAccepted().
		AssertJSONPath("status", "generating").
		JSON[struct {
		ID  int64  `json:"id"`
		URL string `json:"url"`
	}]()
	if started.URL != fmt.Sprintf("/practice/generations/%d", started.ID) {
		t.Fatalf("url = %q", started.URL)
	}
	return as.GetJSON(started.URL).AssertOK().JSON[generationState]()
}

func reply(text string) aitest.Reply {
	return aitest.Text(text).WithUsage(ai.Usage{InputTokens: 300, OutputTokens: 200})
}

func TestGeneratedProblemsAreVerifiedOrRejectedWithACountedReason(t *testing.T) {
	client := tests.New(t)
	var statuses []string
	services.From(client.Context()).Sandbox = ageSandbox(client, &statuses)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	llm := tests.FakeAI(client)
	ready := generate(t, client, as, llm, reply(ageDraft("Club entry", "isAdult", adultRef, 5, 17, 18, 30, 0)))
	if ready.Status != "ready" || ready.ProblemID == nil || ready.Reason != nil || ready.Concept != "basics" {
		t.Fatalf("ready = %+v", ready)
	}
	// The sandbox ran the reference, the starter and four mutants while the
	// generation was verifying.
	if len(statuses) != 6 || statuses[0] != "verifying" {
		t.Errorf("statuses = %v", statuses)
	}
	req := llm.Requests()[0]
	if req.Agent != tutor.AgentGenerator || req.Request.ProviderOptions["response_format"] == nil ||
		!strings.Contains(req.LastUserText(), "Concept: basics") || !strings.Contains(req.LastUserText(), "Story theme: ") {
		t.Errorf("request = %+v", req)
	}
	if used, _ := models.TutorTokensThisMonth(client.Context(), user.ID); used != 500 {
		t.Errorf("tokens = %d, want 500", used)
	}
	p, err := model.Find[models.PracticeProblem](client.Context(), *ready.ProblemID)
	if err != nil {
		t.Fatal(err)
	}
	if p.Source != models.GeneratedSource || !p.Verified("go") || p.Rating != 853 || p.Hash == nil || len(p.Cases.V) != 5 ||
		p.ReviewAI == nil || p.ReviewAI.V.TargetTest != "exactly eighteen" {
		t.Errorf("problem = %+v", p)
	}
	// The reference solution is not in the page.
	as.Get(fmt.Sprintf("/practice/problems/%d", p.ID)).AssertOK().
		AssertInertia("Practice/Problem").
		AssertProp("problem.source", "generated").
		AssertProp("generated", true).
		AssertDontSee("age >= 17 + 1").
		AssertDontSee(`age \u003e= 17 + 1`)

	rejected := map[string]aitest.Reply{
		"reference_fails": reply(ageDraft("Club entry 2", "isAdult", strings.Replace(adultRef, ">=", ">", 1), 6, 17, 18, 31, 1)),
		"weak_tests":      reply(ageDraft("Club entry 3", "isAdult", adultRef, 6, 31, 41, 1, 50)),
		"duplicate":       reply(ageDraft("Voting age", "canVote", adultRef, 0, 30, 18, 17, 5)),
		"overlap":         reply(ageDraft("Club entry 4", "isAdult", adultRef, 5, 17, 18, 60, 70)),
		"bad_json":        reply("Sorry, here is a problem about ages."),
		"offline":         aitest.Fail(tests.Offline()),
	}
	for code, r := range rejected {
		asked := len(llm.Requests())
		if code == "bad_json" {
			llm.For(tutor.AgentGenerator, r)
		}
		got := generate(t, client, as, llm, r)
		// A reply that is not JSON gets one more request.
		if n := len(llm.Requests()) - asked; (n == 2) != (code == "bad_json") {
			t.Errorf("%s: requests = %d", code, n)
		}
		if got.Status != "rejected" || got.ProblemID != nil || got.Reason == nil || *got.Reason == "" {
			t.Errorf("%s: %+v", code, got)
		}
		client.AssertDatabaseHas("practice_generations", map[string]any{"id": got.ID, "reject_code": code})
	}
	// The empty starter does not count as a killed mutant: this reference
	// has two mutants only, and good tests kill both.
	fewMutants := generate(t, client, as, llm, reply(ageDraft("Club entry 5", "isAdult", strings.Replace(adultRef, "17 + 1", "18", 1), 4, 16, 18, 33, 2)))
	if fewMutants.Status != "rejected" || fewMutants.Reason == nil || !strings.Contains(*fewMutants.Reason, "only 2 of 2 mutants") {
		t.Errorf("few mutants = %+v", fewMutants)
	}
	as.GetJSON("/practice/generations/rejects").AssertOK().
		AssertJSONPath("total", float64(7)).
		AssertJSONPath("codes.weak_tests", float64(2)).
		AssertJSONPath("codes.overlap", float64(1))
	client.AssertDatabaseCount("practice_problems", 1)

	list := as.GetJSON("/practice/generations").AssertOK().JSON[[]generationState]()
	if len(list) != 8 || list[0].ID <= list[7].ID || list[7].Status != "ready" {
		t.Errorf("list = %+v", list)
	}
	other := client.Create(factories.User)
	client.ActingAs(&other).GetJSON(fmt.Sprintf("/practice/generations/%d", ready.ID)).AssertNotFound()
	client.ActingAs(&other).GetJSON("/practice/generations").AssertOK().AssertJSON([]any{})
}

// The job is tested directly: the test queue runs it at once, so the error
// of the first try would come back from the request.
func TestAGeneratorErrorRetriesAndThenRejectsTheGeneration(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	llm := tests.FakeAI(client).For(tutor.AgentGenerator, aitest.Fail(errors.New("provider error 500")))
	user := client.Create(factories.User)
	g := models.PracticeGeneration{UserID: user.ID, Concept: "basics", Language: "go", Status: models.GenerationGenerating}
	if err := model.Create(ctx, &g); err != nil {
		t.Fatal(err)
	}
	job := jobs.GenerateProblem{GenerationID: g.ID}
	if job.JobOptions().Tries != 2 {
		t.Errorf("tries = %d", job.JobOptions().Tries)
	}
	err := job.Handle(ctx)
	if err == nil {
		t.Fatal("no error for a retry")
	}
	client.AssertDatabaseHas("practice_generations", map[string]any{"id": g.ID, "status": "generating"})
	if err := job.Failed(ctx, err); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("practice_generations", map[string]any{"id": g.ID, "status": "rejected", "reject_code": "llm_error"})
	client.ActingAs(&user).GetJSON(fmt.Sprintf("/practice/generations/%d", g.ID)).AssertOK().
		AssertJSONPath("reason", "the generator stopped with an error: provider error 500")

	// A job for a disabled student ends without an error and without an LLM call.
	calls := len(llm.Requests())
	off := client.Create(factories.User.State(factories.Disabled))
	skipped := models.PracticeGeneration{UserID: off.ID, Concept: "basics", Language: "go", Status: models.GenerationGenerating}
	if err := model.Create(ctx, &skipped); err != nil {
		t.Fatal(err)
	}
	client.Attempt(jobs.GenerateProblem{GenerationID: skipped.ID}).AssertSucceeded()
	client.AssertDatabaseHas("practice_generations", map[string]any{"id": skipped.ID, "status": "rejected", "reject_code": "disabled"})
	if len(llm.Requests()) != calls {
		t.Errorf("the LLM got a request for a disabled student")
	}
}

func TestGenerationsAreValidatedAndRateLimited(t *testing.T) {
	client := tests.New(t)
	svc := services.From(client.Context())
	svc.GenerationsPerHour = 1
	bad := reply("not json")
	tests.FakeAI(client).For(tutor.AgentGenerator, bad, bad)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)

	as.PostJSON("/practice/generations", map[string]string{"concept": "Basics!", "language": "go"}).AssertInvalid("concept")
	as.PostJSON("/practice/generations", map[string]string{"concept": "basics", "language": "rust"}).AssertInvalid("language")
	as.PostJSON("/practice/generations", map[string]string{"concept": "basics", "language": "go"}).AssertAccepted()
	as.PostJSON("/practice/generations", map[string]string{"concept": "basics", "language": "go"}).
		AssertInvalid("concept").AssertSee("Too many new problems")
	client.PostJSON("/practice/generations", map[string]string{"concept": "basics", "language": "go"}).AssertUnauthorized()
}

// New test: the other tests set no monthly cap, and this one needs a spent budget
// with the three entry points (the request, the job and the stock command).
func TestNoGenerationStartsAfterTheMonthlyTokenBudgetIsUsedUp(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	svc := services.From(ctx)
	llm := tests.FakeAI(client)
	svc.Sandbox = ageSandbox(client, nil)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	svc.TutorLimits = services.TutorLimits{PerMinute: 100, PerDay: 100, MonthlyTokens: 1000}
	if err := models.AddTutorUsage(ctx, user.ID, 600, 400); err != nil {
		t.Fatal(err)
	}

	as.PostJSON("/practice/generations", map[string]string{"concept": "basics", "language": "go"}).
		AssertInvalid("concept").AssertSee("budget for this month")
	client.AssertDatabaseEmpty("practice_generations")

	// A job that was queued before the cap was reached ends with its own code.
	g := models.PracticeGeneration{UserID: user.ID, Concept: "basics", Language: "go", Status: models.GenerationGenerating}
	if err := model.Create(ctx, &g); err != nil {
		t.Fatal(err)
	}
	if err := (jobs.GenerateProblem{GenerationID: g.ID}).Handle(ctx); err != nil {
		t.Fatal(err)
	}
	client.AssertDatabaseHas("practice_generations", map[string]any{"id": g.ID, "status": "rejected", "reject_code": "budget"})

	client.Command("practice:stock --per-concept 2 --concepts basics --yes --user " + user.Email).AssertSuccessful().
		AssertOutputContains("budget is used up")
	llm.AssertPromptedCount(0)
	// The stock run stops at the first budget rejection.
	client.AssertDatabaseCount("practice_generations", 2)
}

func TestAFlaggedProblemLeavesThePickAndTheReviews(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = &runner.Fake{Func: passWhenSolved}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	tried := practiceProblem(t, client, "tried", 850, "basics")
	next := practiceProblem(t, client, "next", 853, "basics")
	practiceProblem(t, client, "later", 1300, "basics")

	client.TravelTo(time.Date(2026, 12, 14, 9, 0, 0, 0, models.StudyZone))
	practiceSubmit(t, as, tried.ID, "package practice\n")
	client.TravelTo(time.Date(2026, 12, 20, 9, 0, 0, 0, models.StudyZone))
	as.GetJSON("/practice/reviews").AssertJSONPath("due.0.slug", "tried")
	as.GetJSON("/practice/pick?language=go").AssertJSONPath("problem.slug", "next")

	as.PostJSON(fmt.Sprintf("/practice/problems/%d/flags", next.ID), map[string]string{}).AssertInvalid("reason")
	as.PostJSON(fmt.Sprintf("/practice/problems/%d/flags", next.ID), map[string]string{"reason": "The tests are wrong."}).AssertNoContent()
	as.PostJSON(fmt.Sprintf("/practice/problems/%d/flags", tried.ID), map[string]string{"reason": "Too easy."}).AssertNoContent()
	as.GetJSON("/practice/pick?language=go").AssertJSONPath("problem.slug", "later")
	as.GetJSON("/practice/reviews").AssertJSONPath("due", []any{})
	client.AssertDatabaseHas("practice_flags", map[string]any{"user_id": user.ID, "problem_id": next.ID, "reason": "The tests are wrong."})

	// A second flag keeps the first reason.
	as.PostJSON(fmt.Sprintf("/practice/problems/%d/flags", next.ID), map[string]string{"reason": "Other."}).AssertNoContent()
	client.AssertDatabaseHas("practice_flags", map[string]any{"user_id": user.ID, "problem_id": next.ID, "reason": "The tests are wrong."})

	// LEN-090: a student's flag does not change the bank for other students.
	client.AssertDatabaseHas("practice_problems", map[string]any{"id": next.ID, "flagged_at": nil})
	other := client.Create(factories.User)
	client.ActingAs(&other).GetJSON("/practice/pick?language=go").AssertJSONPath("problem.slug", "next")

	// An admin's flag takes the problem out of the bank for everyone.
	admin := client.Create(factories.User.State(factories.Admin))
	client.ActingAs(&admin).PostJSON(fmt.Sprintf("/practice/problems/%d/flags", next.ID), map[string]string{"reason": "Broken."}).AssertNoContent()
	client.AssertDatabaseHas("practice_problems", map[string]any{"id": next.ID, "flag_reason": "Broken."})
	client.ActingAs(&other).GetJSON("/practice/pick?language=go").AssertJSONPath("problem.slug", "tried")
}

func TestReviewAICodeFailsOnlyTheTargetTestAndTheFixPasses(t *testing.T) {
	client := tests.New(t)
	services.From(client.Context()).Sandbox = ageSandbox(client, nil)
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	ready := generate(t, client, as, tests.FakeAI(client), reply(ageDraft("Club entry", "isAdult", adultRef, 5, 17, 18, 30, 0)))

	url := fmt.Sprintf("/practice/problems/%d", *ready.ProblemID)
	stored, err := model.Find[models.PracticeProblem](client.Context(), *ready.ProblemID)
	if err != nil || stored.ReviewAI == nil {
		t.Fatalf("problem = %+v, %v", stored, err)
	}
	review := stored.ReviewAI.V
	if !strings.Contains(review.Code, "return age > 17 + 1") {
		t.Fatalf("code = %q", review.Code)
	}
	as.Get(url + "?language=go").AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("features.reviewAI", true).Etc()
	})
	as.Get(url + "/review-ai").AssertOK().AssertInertia("Practice/ReviewAI").
		AssertInertiaMatches(func(props *webtest.JSON) {
			props.Equals("review.language", "go").
				Equals("review.file", "solution.go").
				Equals("review.targetTest", "exactly eighteen").
				Equals("review.code", review.Code).
				Equals("review.lineCheck", true).
				Equals("backUrl", url+"?language=go").Etc()
		})

	// The line of the bug is the one line that differs from the reference.
	bug := slices.IndexFunc(strings.Split(review.Code, "\n"), func(l string) bool { return strings.Contains(l, "age > 17 + 1") }) + 1
	as.PostJSON(url+"/review-ai/lines", map[string]int{"line": 1}).AssertOK().AssertJSONPath("correct", false)
	as.PostJSON(url+"/review-ai/lines", map[string]int{"line": bug}).AssertOK().AssertJSONPath("correct", true)
	as.PostJSON(url+"/review-ai/lines", map[string]int{}).AssertInvalid("line")

	run := func(code string) map[string]any {
		started := as.PostJSON(url+"/runs", map[string]any{
			"language": "go", "mode": "run", "files": []runner.File{{Name: "solution.go", Content: code}},
		}).AssertAccepted().JSON[struct {
			ID int64 `json:"id"`
		}]()
		return as.GetJSON(fmt.Sprintf("/runs/%d", started.ID)).AssertOK().JSON[map[string]any]()
	}
	buggy := run(review.Code)
	if buggy["status"] != "failed" || strings.Count(buggy["output"].(string), "--- FAIL: TestIsAdult/") != 1 {
		t.Errorf("buggy run = %v", buggy)
	}
	if fixed := run(strings.Replace(review.Code, "age > 17 + 1", "age >= 17 + 1", 1)); fixed["status"] != "passed" {
		t.Errorf("fixed run = %v", fixed)
	}
	client.AssertDatabaseEmpty("practice_attempts")

	// An imported problem has no Review AI code.
	imported := practiceProblem(t, client, "imported", 850, "basics")
	as.Get(fmt.Sprintf("/practice/problems/%d/review-ai", imported.ID)).AssertNotFound()
	as.PostJSON(fmt.Sprintf("/practice/problems/%d/review-ai/lines", imported.ID), map[string]int{"line": 1}).AssertNotFound()
	as.Get(fmt.Sprintf("/practice/problems/%d?language=go", imported.ID)).AssertInertiaMatches(func(props *webtest.JSON) {
		props.Equals("features.reviewAI", false).Etc()
	})
}

func TestTheTutorGradesTheExplanationOfAPassedRun(t *testing.T) {
	client := tests.New(t)
	svc := services.From(client.Context())
	svc.Sandbox = &runner.Fake{Func: passWhenSolved}
	user := client.Create(factories.User)
	as := client.ActingAs(&user)
	p := practiceProblem(t, client, "target", 850, "basics")
	passed := practiceSubmit(t, as, p.ID, "solved")
	if passed.Status != "passed" {
		t.Fatalf("run = %+v", passed)
	}
	failed := practiceSubmit(t, as, p.ID, "package practice\n")
	runs, _ := model.Query[models.Run]().WhereEq("user_id", user.ID).OrderBy("id").Pluck[int64](client.Context(), "id")
	url := fmt.Sprintf("/practice/problems/%d/explanations", p.ID)
	text := "I loop over the list once and keep the best value, so the cost is linear."

	grader := tests.FakeAI(client).For(tutor.AgentGrader,
		aitest.Text(`{"grade": 2, "feedback": "Correct. Say what happens with an empty list."}`).WithUsage(ai.Usage{InputTokens: 90, OutputTokens: 20}))
	as.PostJSON(url, map[string]any{"text": text, "runId": runs[0]}).AssertOK().
		AssertJSONPath("grade", float64(2)).
		AssertJSONPath("maxGrade", float64(3)).
		AssertJSONPath("feedback", "Correct. Say what happens with an empty list.")
	if req := grader.Requests()[0]; req.Request.ProviderOptions["response_format"] == nil || !strings.Contains(req.LastUserText(), "solved") || !strings.Contains(req.LastUserText(), text) {
		t.Errorf("request = %+v", req)
	}
	client.AssertDatabaseHas("practice_explanations", map[string]any{"user_id": user.ID, "problem_id": p.ID, "run_id": runs[0], "grade": 2})
	if used, _ := models.TutorTokensThisMonth(client.Context(), user.ID); used != 110 {
		t.Errorf("tokens = %d, want 110", used)
	}

	_ = failed
	as.PostJSON(url, map[string]any{"text": text, "runId": runs[1]}).AssertInvalid("runId")
	as.PostJSON(url, map[string]any{"text": "short", "runId": runs[0]}).AssertInvalid("text")
	other := client.Create(factories.User)
	client.ActingAs(&other).PostJSON(url, map[string]any{"text": text, "runId": runs[0]}).AssertInvalid("runId")

	grader.For(tutor.AgentGrader, aitest.Fail(tests.Offline()))
	as.PostJSON(url, map[string]any{"text": text, "runId": runs[0]}).AssertStatus(503).
		AssertJSONPath("offline", true).AssertDontSee("dial tcp")
	// An offline provider got no request, so no tokens are counted.
	if used, _ := models.TutorTokensThisMonth(client.Context(), user.ID); used != 110 {
		t.Errorf("tokens after offline = %d, want 110", used)
	}
	// A reasoning model can use all tokens on reasoning: no grade, but the tokens count.
	grader.For(tutor.AgentGrader, aitest.Text("").WithUsage(ai.Usage{InputTokens: 90, OutputTokens: 600}).WithFinishReason(ai.FinishLength))
	as.PostJSON(url, map[string]any{"text": text, "runId": runs[0]}).AssertStatus(502).
		AssertJSONPath("message", "The tutor gave no grade. Try again.")
	if used, _ := models.TutorTokensThisMonth(client.Context(), user.ID); used != 800 {
		t.Errorf("tokens after a cut-off grade = %d, want 800", used)
	}

	svc.TutorLimits = services.TutorLimits{PerMinute: 100, PerDay: 100, MonthlyTokens: 100}
	as.PostJSON(url, map[string]any{"text": text, "runId": runs[0]}).AssertInvalid("text").AssertSee("budget for this month")
	client.AssertDatabaseCount("practice_explanations", 1)
}
