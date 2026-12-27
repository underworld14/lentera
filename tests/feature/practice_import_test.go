package feature_test

import (
	"strings"
	"testing"

	"go.laravel.com/model"

	"app/models"
	"app/runner"
	"app/services"
	"app/tests"
)

// starterFails acts as the sandbox for the empty starters: each language
// prints the line that shows that its tests ran and failed. The Python
// tests of shout pass, so the fake shows a weak test too.
func starterFails(job runner.Job) (runner.Result, error) {
	for _, f := range job.Files {
		switch f.Name {
		case "solution_test.go":
			return runner.Result{ExitCode: 1, Output: "--- FAIL: TestAddTwo (0.00s)\nFAIL\n"}, nil
		case "test_solution.py":
			if strings.Contains(f.Content, "shout(") {
				return runner.Result{Output: "3 passed in 0.01s\n"}, nil
			}
			return runner.Result{ExitCode: 1, Output: "3 failed in 0.02s\n"}, nil
		case "solution.test.ts":
			return runner.Result{ExitCode: 1, Output: "FAIL one\n0 of 3 cases pass\n"}, nil
		}
	}
	return runner.Result{ExitCode: 2, Output: "no test file"}, nil
}

func TestPracticeImportLoadsAndVerifiesTheBank(t *testing.T) {
	client := tests.New(t)
	fake := &runner.Fake{Func: starterFails}
	services.From(client.Context()).Sandbox = fake

	client.Command("practice:import").AssertSuccessful().
		AssertOutputContains("7 exercises, 4 imported, 3 skipped, 1 error cases left out").
		AssertOutputContains("typescript 3 imported, 1 skipped").
		AssertOutputContains("skipped: 1 deprecated").
		AssertErrorOutputContains("Queued 4 sandbox verifications")

	if n := len(fake.Jobs()); n != 11 {
		t.Errorf("sandbox jobs = %d, want 11", n)
	}
	ctx := client.Context()
	add, err := model.Query[models.PracticeProblem]().WhereEq("slug", "add-numbers").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if add.Status != models.ProblemVerified || add.License != "MIT" ||
		add.Source != "exercism/problem-specifications/exercises/add-numbers" || add.Rating != 1200 ||
		len(add.Cases.V) != 3 || add.Hash != nil {
		t.Errorf("add-numbers = %+v", add)
	}
	for _, lang := range []string{"go", "python", "typescript"} {
		if !add.Verified(lang) {
			t.Errorf("add-numbers %s = %+v", lang, add.Languages.V[lang].Status)
		}
	}

	shout, err := model.Query[models.PracticeProblem]().WhereEq("slug", "shout").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	py := shout.Languages.V["python"]
	if shout.Status != models.ProblemVerified || py.Status != models.LanguageRejected || !strings.Contains(py.Reason, "starter passes") {
		t.Errorf("shout = %s, python = %+v", shout.Status, py.Status)
	}
}

func TestPracticeImportAgainKeepsTheRating(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	client.Command("practice:import --no-verify").AssertSuccessful().
		AssertOutputContains("The problems wait for verification")
	add, err := model.Query[models.PracticeProblem]().WhereEq("slug", "add-numbers").First(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := model.Query[models.PracticeProblem]().WhereEq("id", add.ID).Update(ctx, map[string]any{"rating": 1333.0}); err != nil {
		t.Fatal(err)
	}
	client.Command("practice:import --no-verify").AssertSuccessful()
	again, err := model.Find[models.PracticeProblem](ctx, add.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.Rating != 1333 || again.Status != models.ProblemImported {
		t.Errorf("after the second import: rating %v, status %s", again.Rating, again.Status)
	}
	if n, _ := model.Query[models.PracticeProblem]().Count(ctx); n != 4 {
		t.Errorf("problems = %d, want 4", n)
	}
}
