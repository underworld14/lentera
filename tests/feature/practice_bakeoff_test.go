package feature_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"app/services"
	"app/tests"
	"app/tutor"
)

// New test file: the bake-off command (LEN-034) is new.

// generatorProvider acts as OpenRouter for the generator. Each model gives
// its reply and its cost. A model without a cost sends tokens only. It
// keeps the request bodies.
func generatorProvider(t *testing.T, replies map[string]string, costs map[string]float64) (*httptest.Server, func() []map[string]any) {
	t.Helper()
	var mu sync.Mutex
	var bodies []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		bodies = append(bodies, body)
		mu.Unlock()
		name, _ := body["model"].(string)
		text, ok := replies[name]
		if !ok {
			http.Error(w, `{"error":{"message":"no such model"}}`, http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		content, _ := json.Marshal(text)
		fmt.Fprintf(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{\"content\":%s}}]}\n\n", name, content)
		usage := `{"prompt_tokens":300,"completion_tokens":200,"total_tokens":500}`
		if cost, ok := costs[name]; ok {
			usage = fmt.Sprintf(`{"prompt_tokens":300,"completion_tokens":200,"total_tokens":500,"cost":%g}`, cost)
		}
		fmt.Fprintf(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":%q,\"choices\":[],\"usage\":%s}\n\n", name, usage)
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv, func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any(nil), bodies...)
	}
}

func TestTheBakeOffComparesTheModelsOnTheSameProblems(t *testing.T) {
	client := tests.New(t)
	svc := services.From(client.Context())
	svc.Sandbox = ageSandbox(client, nil)
	srv, bodies := generatorProvider(t, map[string]string{
		"acme/good-v1": ageDraft("Club entry", "isAdult", adultRef, 5, 17, 18, 30, 0),
		"weak":         ageDraft("Club entry", "isAdult", adultRef, 6, 31, 41, 1, 50),
		"acme/broken":  "Sorry, here is a problem about ages.",
	}, map[string]float64{"acme/good-v1": 0.002, "weak": 0.001})
	svc.GeneratorLLM = tutor.Config{BaseURL: srv.URL, APIKey: "test"}
	svc.BakeOffModels = "good=acme/old,broken=acme/broken"
	out := filepath.Join(t.TempDir(), "bakeoff.md")
	args := "practice:bakeoff --models good,weak,broken --count 2 --concepts basics --map good=acme/good-v1 --prices broken=1/2 --out " + out

	// Without --yes the command shows the plan and sends nothing.
	client.Command(args).AssertSuccessful().
		AssertOutputContains("The bake-off sends 6 requests: 3 models x 2 go problems (basics).").
		AssertOutputContains("good -> acme/good-v1 (provider cost only)").
		AssertOutputContains("broken -> acme/broken (provider cost, else $1/$2 per million tokens)").
		AssertOutputContains("Nothing was sent")
	if n := len(bodies()); n != 0 {
		t.Fatalf("requests without --yes = %d", n)
	}

	client.Command(args + " --yes").AssertSuccessful().
		AssertOutputContains("| good | acme/good-v1 | 2/2 | 100% | $0.00200 |").
		AssertOutputContains("| weak | weak | 0/2 | 0% | n/a |").
		AssertOutputContains("| provider | weak_tests 2 |").
		AssertOutputContains("| broken | acme/broken | 0/2 | 0% | n/a |").
		AssertOutputContains("| price table | bad_json 2 |").
		AssertOutputContains("Wrote " + out)

	sent := bodies()
	if len(sent) != 6 {
		t.Fatalf("requests = %d, want 6", len(sent))
	}
	// Each model gets the same two prompts.
	prompt := func(b map[string]any) string {
		msgs, _ := b["messages"].([]any)
		last, _ := msgs[len(msgs)-1].(map[string]any)
		s, _ := last["content"].(string)
		return s
	}
	for i, b := range sent {
		provider, _ := b["provider"].(map[string]any)
		usage, _ := b["usage"].(map[string]any)
		if provider["require_parameters"] != true || usage["include"] != true {
			t.Errorf("request %d = %v", i, b)
		}
		if prompt(b) != prompt(sent[i%2]) || !strings.Contains(prompt(b), "Concept: basics") {
			t.Errorf("request %d prompt = %q", i, prompt(b))
		}
	}
	report, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(report), "# Generator bake-off") || !strings.Contains(string(report), "| Candidate | Provider model |") {
		t.Errorf("report = %s", report)
	}
	// The bake-off does not add problems to the bank.
	client.AssertDatabaseCount("practice_problems", 0)
	client.AssertDatabaseCount("practice_generations", 0)
}

func TestTheBakeOffNeedsAKeyAndConcepts(t *testing.T) {
	client := tests.New(t)
	client.Command("practice:bakeoff --count 1").AssertFailed().
		AssertErrorOutputContains("the bank has no concepts")
	client.Command("practice:bakeoff --count 1 --concepts basics").AssertSuccessful().
		AssertOutputContains("The bake-off sends 4 requests").
		AssertOutputContains("qwen4-35b-a3b -> qwen4-35b-a3b").
		AssertOutputContains("gpt-6-luna -> gpt-6-luna")
	client.Command("practice:bakeoff --count 1 --concepts basics --yes").AssertFailed().
		AssertErrorOutputContains("LLM_API_KEY is not set")
}
