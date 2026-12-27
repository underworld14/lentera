package feature_test

import (
	"context"
	"fmt"
	"iter"
	"sync"
	"testing"

	"app/database/factories"
	"app/models"
	"app/practice"
	"app/services"
	"app/tests"
	"app/tutor"
)

// New test file: the offline stock command (LEN-062) is new.

// scripted is a generator that gives its replies in turn.
type scripted struct {
	mu      sync.Mutex
	replies []string
	usage   tutor.Usage
	asked   int
}

func (s *scripted) Stream(ctx context.Context, req tutor.Request) iter.Seq2[tutor.Chunk, error] {
	s.mu.Lock()
	text := s.replies[s.asked%len(s.replies)]
	s.asked++
	s.mu.Unlock()
	return (&tutor.Fake{Chunks: []string{text}, Usage: s.usage}).Stream(ctx, req)
}

func TestTheStockCommandFillsEachConceptAndResumes(t *testing.T) {
	client := tests.New(t)
	svc := services.From(client.Context())
	svc.Sandbox = ageSandbox(client, nil)
	// A student signs up first: the command must still use the first admin.
	client.Create(factories.User)
	owner := client.Create(factories.User.State(factories.Admin))
	practiceProblem(t, client, "basic", 600, "basics")
	practiceProblem(t, client, "loop", 853, "loops")
	llm := &scripted{usage: tutor.Usage{PromptTokens: 30, CompletionTokens: 20}, replies: []string{
		"Sorry, here is a problem about ages.",
		ageDraft("Club entry", "isAdult", adultRef, 5, 17, 18, 30, 0),
		ageDraft("Bus ticket", "isAdult", adultRef, 7, 16, 18, 45, 3),
	}}
	svc.Generator = llm
	svc.GeneratorLLM.Model = "acme/gen"

	// The test unlock file locks loops, so the default is basics only.
	client.Command("practice:stock --per-concept 2").AssertSuccessful().
		AssertOutputContains("Stock target: 2 verified go problems per concept, 1 concepts, 1 problems missing.").
		AssertOutputContains("Nothing was sent")
	if llm.asked != 0 {
		t.Fatalf("requests without --yes = %d", llm.asked)
	}

	// A flagged problem is not stock: practice never picks it.
	flagged := practiceProblem(t, client, "flagged", 700, "basics")
	if err := practice.Flag(client.Context(), owner, flagged.ID, "Wrong tests."); err != nil {
		t.Fatal(err)
	}
	// The first reply is not JSON, so the generator asks once more. The
	// retry gives the problem, and both calls count as tokens.
	client.Command("practice:stock --per-concept 2 --yes").AssertSuccessful().
		AssertOutputContains("| basics | 1 | 1 | 0 | 2 | none |").
		AssertOutputMissing("| loops |")
	if used, _ := models.TutorTokensThisMonth(client.Context(), owner.ID); used != 100 {
		t.Errorf("tokens = %d, want 100 for two calls", used)
	}
	client.Command("practice:stock --per-concept 2 --concepts basics,loops --yes").AssertSuccessful().
		AssertOutputContains("| basics | 2 | 0 | 0 | 2 | none |").
		AssertOutputContains("| loops | 1 | 1 | 0 | 2 | none |")
	if llm.asked != 3 {
		t.Errorf("requests = %d, want 3", llm.asked)
	}
	client.AssertDatabaseCount("practice_problems", 5)
	client.AssertDatabaseHas("practice_generations", map[string]any{"user_id": owner.ID, "concept": "loops", "status": "ready"})

	// A second run counts the stock first and sends nothing.
	client.Command("practice:stock --per-concept 2 --concepts basics,loops --yes").AssertSuccessful().
		AssertOutputContains("0 problems missing").
		AssertOutputContains("| loops | 2 | 0 | 0 | 2 | none |")
	if llm.asked != 3 {
		t.Errorf("requests after the resume = %d, want 3", llm.asked)
	}

	// Without the provider, the run stops at the first offline rejection
	// and practice still picks from the stock.
	svc.Generator = &tutor.Fake{Err: fmt.Errorf("%w: dial tcp", tutor.ErrOffline)}
	client.Command("practice:stock --per-concept 3 --concepts loops --yes").AssertSuccessful().
		AssertOutputContains("| loops | 2 | 0 | 0 | 2 | none |").
		AssertOutputContains("The generator is offline")
	client.AssertDatabaseCount("practice_generations", 3)
	client.AssertDatabaseHas("practice_generations", map[string]any{"id": 3, "reject_code": "offline"})
	client.ActingAs(&owner).GetJSON("/practice/pick?language=go").AssertOK().AssertSee(`"source":"generated"`)
}

func TestTheStockCommandCanUseTheBatchVariant(t *testing.T) {
	client := tests.New(t)
	svc := services.From(client.Context())
	client.Create(factories.User.State(factories.Admin))
	svc.GeneratorLLM.Model = "acme/gen"
	client.Command("practice:stock --per-concept 1 --concepts basics --batch").AssertSuccessful().
		AssertOutputContains("The run sends 1 to 3 generator requests to acme/gen:batch.")
	client.Command("practice:stock --per-concept 1 --concepts basics").AssertSuccessful().
		AssertOutputContains("generator requests to acme/gen.")
}

// LEN-090: the command uses one user, the first admin or the user of
// --user, never the first row of the users table.
func TestTheStockCommandUsesOneUser(t *testing.T) {
	client := tests.New(t)
	client.Command("practice:stock --per-concept 1 --concepts basics").AssertFailed().
		AssertErrorOutputContains("no admin user")

	student := client.Create(factories.User)
	client.Command("practice:stock --per-concept 1 --concepts basics --user nobody@example.com").AssertFailed().
		AssertErrorOutputContains(`no user has the email "nobody@example.com"`)
	client.Command("practice:stock --per-concept 1 --concepts basics --user " + student.Email).AssertSuccessful()
}
