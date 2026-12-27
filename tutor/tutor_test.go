package tutor_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"app/tutor"
)

// provider is a small OpenAI-compatible chat server. It streams words as
// chunks and records the last request body.
func provider(t *testing.T, words []string) (*httptest.Server, *map[string]any) {
	t.Helper()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, `{"error":{"message":"bad request"}}`, http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, word := range words {
			fmt.Fprintf(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"content\":%q}}]}\n\n", word)
		}
		fmt.Fprint(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[],\"usage\":{\"prompt_tokens\":12,\"completion_tokens\":3,\"total_tokens\":15,\"cost\":0.00042}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestClientStreamsTextAndUsage(t *testing.T) {
	srv, got := provider(t, []string{"Use ", "a ", "loop."})
	client := tutor.NewClient(tutor.Config{BaseURL: srv.URL + "/api/v1", APIKey: "test-key", Model: "test/model"})

	var text strings.Builder
	var usage *tutor.Usage
	for chunk, err := range client.Stream(t.Context(), tutor.Request{
		System:    "You are a tutor.",
		Messages:  []tutor.Message{{Role: tutor.RoleUser, Content: "How do I sum?"}},
		MaxTokens: 200,
		// With no ReasoningEffort in the config, the model may not reason.
		Effort: "medium",
	}) {
		if err != nil {
			t.Fatal(err)
		}
		text.WriteString(chunk.Text)
		if chunk.Usage != nil {
			usage = chunk.Usage
		}
	}

	if text.String() != "Use a loop." {
		t.Errorf("text = %q", text.String())
	}
	if usage == nil || usage.PromptTokens != 12 || usage.CompletionTokens != 3 || usage.Total() != 15 {
		t.Errorf("usage = %+v", usage)
	}
	body := *got
	if body["model"] != "test/model" || body["stream"] != true || body["max_completion_tokens"] != float64(200) {
		t.Errorf("request body = %v", body)
	}
	if _, ok := body["reasoning_effort"]; ok {
		t.Errorf("reasoning_effort = %v, want none without a configured effort", body["reasoning_effort"])
	}
	if _, ok := body["models"]; ok {
		t.Errorf("models = %v, want none without fallbacks", body["models"])
	}
	// Every request, not only the JSON mode, needs providers that support its parameters.
	if p, _ := body["provider"].(map[string]any); p["require_parameters"] != true {
		t.Errorf("provider = %v, want require_parameters", body["provider"])
	}
	messages, _ := body["messages"].([]any)
	if len(messages) != 2 || messages[0].(map[string]any)["role"] != "system" || messages[1].(map[string]any)["role"] != "user" {
		t.Errorf("messages = %v", messages)
	}
}

// The problem generator (LEN-056) asks for one JSON object and needs
// providers that support the JSON mode. The bake-off (LEN-034) also asks
// OpenRouter for the cost of each answer.
func TestCompleteAsksForJSONWithRequiredParameters(t *testing.T) {
	srv, got := provider(t, []string{`{"title":`, `"Sum"}`})
	client := tutor.NewClient(tutor.Config{BaseURL: srv.URL + "/api/v1", APIKey: "test-key", Model: "test/model", ReasoningEffort: "minimal", FallbackModels: []string{"test/paid"}})

	text, usage, err := tutor.Complete(t.Context(), client, tutor.Request{
		Messages: []tutor.Message{{Role: tutor.RoleUser, Content: "Make a problem."}},
		JSON:     true,
		Cost:     true,
		Effort:   "medium",
	})
	if err != nil || text != `{"title":"Sum"}` || usage.Total() != 15 || usage.Cost != 0.00042 {
		t.Fatalf("Complete = %q %+v %v", text, usage, err)
	}
	body := *got
	format, _ := body["response_format"].(map[string]any)
	provider, _ := body["provider"].(map[string]any)
	accounting, _ := body["usage"].(map[string]any)
	if models, _ := body["models"].([]any); len(models) != 2 || models[0] != "test/model" || models[1] != "test/paid" {
		t.Errorf("models = %v, want the model and then its fallback", body["models"])
	}
	if format["type"] != "json_object" || provider["require_parameters"] != true || accounting["include"] != true || body["reasoning_effort"] != "medium" {
		t.Errorf("request body = %v", body)
	}
}

func TestClientWithoutKeyOrModelIsNotConfigured(t *testing.T) {
	for _, cfg := range []tutor.Config{{Model: "m"}, {APIKey: "k"}} {
		for _, err := range tutor.NewClient(cfg).Stream(t.Context(), tutor.Request{}) {
			if !errors.Is(err, tutor.ErrNotConfigured) {
				t.Errorf("%+v: err = %v", cfg, err)
			}
		}
	}
}

func TestClientReturnsProviderErrors(t *testing.T) {
	srv, _ := provider(t, nil)
	client := tutor.NewClient(tutor.Config{BaseURL: srv.URL + "/api/v1", APIKey: "wrong-key", Model: "m"})
	var failed error
	for _, err := range client.Stream(t.Context(), tutor.Request{Messages: []tutor.Message{{Role: tutor.RoleUser, Content: "hi"}}}) {
		failed = err
	}
	if failed == nil || !strings.Contains(failed.Error(), "401") {
		t.Errorf("err = %v, want a 401 error", failed)
	}
	if errors.Is(failed, tutor.ErrOffline) {
		t.Errorf("err = %v; an API error is not an offline error", failed)
	}
}

func TestClientReportsAnUnreachableProviderAsOffline(t *testing.T) {
	up := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(up.Close)
	if !tutor.NewClient(tutor.Config{BaseURL: up.URL + "/api/v1", APIKey: "k", Model: "m"}).Reachable(t.Context()) {
		t.Error("a running provider is not reachable")
	}

	srv := httptest.NewServer(http.NotFoundHandler())
	base := srv.URL + "/api/v1"
	srv.Close()

	client := tutor.NewClient(tutor.Config{BaseURL: base, APIKey: "test-key", Model: "m"})
	if client.Reachable(t.Context()) || tutor.Reachable(t.Context(), client) {
		t.Error("a closed port is reachable")
	}
	var failed error
	for _, err := range client.Stream(t.Context(), tutor.Request{Messages: []tutor.Message{{Role: tutor.RoleUser, Content: "hi"}}}) {
		failed = err
	}
	if !errors.Is(failed, tutor.ErrOffline) {
		t.Errorf("err = %v, want ErrOffline", failed)
	}
}

func TestFakeRecordsRequestsAndYieldsItsAnswer(t *testing.T) {
	fake := &tutor.Fake{Chunks: []string{"a", "b"}, Usage: tutor.Usage{PromptTokens: 1, CompletionTokens: 2}}
	var text string
	var usage int64
	for chunk, err := range fake.Stream(t.Context(), tutor.Request{System: "s"}) {
		if err != nil {
			t.Fatal(err)
		}
		text += chunk.Text
		if chunk.Usage != nil {
			usage = chunk.Usage.Total()
		}
	}
	if text != "ab" || usage != 3 || len(fake.Requests()) != 1 || fake.Requests()[0].System != "s" {
		t.Errorf("text %q, usage %d, requests %+v", text, usage, fake.Requests())
	}
}

func TestCompleteCountsNoTokensWhenTheProviderWasNotReached(t *testing.T) {
	req := tutor.Request{System: "system text", Messages: []tutor.Message{{Role: tutor.RoleUser, Content: "a long enough question"}}}
	for _, err := range []error{tutor.ErrOffline, tutor.ErrNotConfigured} {
		if _, usage, got := tutor.Complete(t.Context(), &tutor.Fake{Err: err}, req); !errors.Is(got, err) || usage != (tutor.Usage{}) {
			t.Errorf("%v: usage = %+v, err = %v; want zero usage", err, usage, got)
		}
	}
	// A failure after the provider got the request still costs tokens.
	if _, usage, err := tutor.Complete(t.Context(), &tutor.Fake{Err: errors.New("provider error 500")}, req); err == nil || usage.PromptTokens == 0 {
		t.Errorf("usage = %+v, err = %v; want an estimate", usage, err)
	}
}

// provider() sends no finish_reason, so this test has its own server.
func TestClientReportsAnAnswerCutOffAtTheTokenLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Check\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"length\"}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"1\",\"object\":\"chat.completion.chunk\",\"created\":1,\"model\":\"m\",\"choices\":[],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":800,\"total_tokens\":810}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	client := tutor.NewClient(tutor.Config{BaseURL: srv.URL + "/api/v1", APIKey: "test-key", Model: "test/model"})

	text, usage, err := tutor.Complete(t.Context(), client, tutor.Request{Messages: []tutor.Message{{Role: tutor.RoleUser, Content: "Hi"}}})
	if !errors.Is(err, tutor.ErrCutOff) || text != "Check" || usage.CompletionTokens != 800 {
		t.Errorf("Complete = %q %+v %v, want the partial text, the usage and ErrCutOff", text, usage, err)
	}
}
