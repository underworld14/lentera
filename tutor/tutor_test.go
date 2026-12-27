package tutor_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"

	"app/tests"
	"app/tutor"
)

const usageChunk = `{"choices":[],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15,"cost":0.00042}}`

// provider is a small OpenAI-compatible chat server. It sends the chunks as
// they are and records the last request body.
func provider(t *testing.T, chunks ...string) (tutor.Config, *map[string]any) {
	t.Helper()
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, `{"error":{"message":"bad request"}}`, http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		got = nil
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, chunk := range append(chunks, "[DONE]") {
			fmt.Fprintf(w, "data: %s\n\n", chunk)
		}
	}))
	t.Cleanup(srv.Close)
	return tutor.Config{BaseURL: srv.URL + "/api/v1", APIKey: "test-key", Model: "test/model"}, &got
}

func word(text string) string {
	return fmt.Sprintf(`{"choices":[{"index":0,"delta":{"content":%q}}]}`, text)
}

func TestAskStreamsTextAndUsage(t *testing.T) {
	ctx := tests.New(t).Context()
	cfg, got := provider(t, word("Use "), word("a "), word("loop."), usageChunk)

	var pieces []string
	// With no ReasoningEffort in the config, the model may not reason.
	agent := cfg.Agent(tutor.AgentTutor, tutor.Call{MaxTokens: 200, Effort: "medium"}).Instructions("You are a tutor.")
	text, usage, err := tutor.Ask(ctx, agent.Prompt("How do I sum?"), func(ev ai.StreamEvent[string]) error {
		if ev.Kind == ai.StreamEventTextDelta {
			pieces = append(pieces, ev.Delta)
		}
		return nil
	})
	if err != nil || text != "Use a loop." || strings.Join(pieces, "|") != "Use |a |loop." {
		t.Fatalf("Ask = %q %v, pieces %q", text, err, pieces)
	}
	if usage != (tutor.Usage{PromptTokens: 12, CompletionTokens: 3, Cost: 0.00042}) || usage.Total() != 15 {
		t.Errorf("usage = %+v", usage)
	}
	body := *got
	if body["model"] != "test/model" || body["stream"] != true || body["max_tokens"] != float64(200) {
		t.Errorf("request body = %v", body)
	}
	for _, key := range []string{"reasoning_effort", "models", "usage", "response_format"} {
		if v, ok := body[key]; ok {
			t.Errorf("%s = %v, want none", key, v)
		}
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
func TestAskSendsTheOptionsOfTheCall(t *testing.T) {
	ctx := tests.New(t).Context()
	cfg, got := provider(t, word(`{"title":`), word(`"Sum"}`), usageChunk)
	cfg.ReasoningEffort = "minimal"
	cfg.FallbackModels = []string{"test/paid"}

	agent := cfg.Agent(tutor.AgentGenerator, tutor.Call{JSON: true, Cost: true, Effort: "medium"})
	if text, _, err := tutor.Ask(ctx, agent.Prompt("Make a problem."), nil); err != nil || text != `{"title":"Sum"}` {
		t.Fatalf("Ask = %q %v", text, err)
	}
	body := *got
	if models, _ := body["models"].([]any); len(models) != 2 || models[0] != "test/model" || models[1] != "test/paid" {
		t.Errorf("models = %v, want the model and then its fallback", body["models"])
	}
	format, _ := body["response_format"].(map[string]any)
	accounting, _ := body["usage"].(map[string]any)
	if format["type"] != "json_object" || accounting["include"] != true || body["reasoning_effort"] != "medium" {
		t.Errorf("request body = %v", body)
	}

	if _, _, err := tutor.Ask(ctx, cfg.Agent(tutor.AgentTutor, tutor.Call{}).Prompt("Hi"), nil); err != nil {
		t.Fatal(err)
	}
	if (*got)["reasoning_effort"] != "minimal" {
		t.Errorf("reasoning_effort = %v, want the effort of the config", (*got)["reasoning_effort"])
	}
}

func TestAskWithoutKeyOrModelIsNotConfigured(t *testing.T) {
	client := tests.New(t)
	fake := aitest.New(client)
	for _, cfg := range []tutor.Config{{Model: "m"}, {APIKey: "k"}} {
		_, usage, err := tutor.Ask(client.Context(), cfg.Agent(tutor.AgentTutor, tutor.Call{}).Prompt("Hi"), nil)
		if cfg.Ready() || !errors.Is(err, tutor.ErrNotConfigured) || usage != (tutor.Usage{}) {
			t.Errorf("%+v: usage = %+v, err = %v", cfg, usage, err)
		}
	}
	fake.AssertPromptedCount(0)
}

func TestAskReturnsProviderErrors(t *testing.T) {
	ctx := tests.New(t).Context()
	cfg, _ := provider(t)
	cfg.APIKey = "wrong-key"
	_, usage, err := tutor.Ask(ctx, cfg.Agent(tutor.AgentTutor, tutor.Call{}).Prompt("a long enough question"), nil)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("err = %v, want a 401 error", err)
	}
	if errors.Is(err, tutor.ErrOffline) {
		t.Errorf("err = %v; an API error is not an offline error", err)
	}
	// The provider got the request, so it can cost tokens.
	if usage.PromptTokens == 0 {
		t.Errorf("usage = %+v, want an estimate", usage)
	}
}

func TestAskReportsAnUnreachableProviderAsOffline(t *testing.T) {
	ctx := tests.New(t).Context()
	up := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(up.Close)
	if !(tutor.Config{BaseURL: up.URL + "/api/v1"}).Reachable(ctx) {
		t.Error("a running provider is not reachable")
	}

	srv := httptest.NewServer(http.NotFoundHandler())
	cfg := tutor.Config{BaseURL: srv.URL + "/api/v1", APIKey: "test-key", Model: "m"}
	srv.Close()
	if cfg.Reachable(ctx) {
		t.Error("a closed port is reachable")
	}
	_, usage, err := tutor.Ask(ctx, cfg.Agent(tutor.AgentTutor, tutor.Call{}).Prompt("Hi"), nil)
	if !errors.Is(err, tutor.ErrOffline) || usage != (tutor.Usage{}) {
		t.Errorf("usage = %+v, err = %v, want ErrOffline and no tokens", usage, err)
	}
}

func TestAskEstimatesTheTokensWhenTheProviderSendsNone(t *testing.T) {
	ctx := tests.New(t).Context()
	cfg, _ := provider(t, word("12345"))
	agent := cfg.Agent(tutor.AgentTutor, tutor.Call{}).Instructions("12345678")
	_, usage, err := tutor.Ask(ctx, agent.Prompt("1234"), nil)
	if err != nil || usage != (tutor.Usage{PromptTokens: 3, CompletionTokens: 2}) {
		t.Errorf("usage = %+v, err = %v, want four characters per token", usage, err)
	}
}

func TestAskReportsAnAnswerCutOffAtTheTokenLimit(t *testing.T) {
	ctx := tests.New(t).Context()
	cfg, _ := provider(t, word("Check"), `{"choices":[{"index":0,"delta":{},"finish_reason":"length"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":10,"completion_tokens":800,"total_tokens":810}}`)
	text, usage, err := tutor.Ask(ctx, cfg.Agent(tutor.AgentTutor, tutor.Call{}).Prompt("Hi"), nil)
	if !errors.Is(err, tutor.ErrCutOff) || text != "Check" || usage.CompletionTokens != 800 {
		t.Errorf("Ask = %q %+v %v, want the partial text, the usage and ErrCutOff", text, usage, err)
	}
}

func TestAskStopsASlowProviderWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithTimeout(tests.New(t).Context(), 50*time.Millisecond)
	defer cancel()
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-stop }))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(stop) })
	cfg := tutor.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "m"}
	_, _, err := tutor.Ask(ctx, cfg.Agent(tutor.AgentTutor, tutor.Call{}).Prompt("Hi"), nil)
	if err == nil || errors.Is(err, tutor.ErrOffline) {
		t.Errorf("err = %v, want a timeout that is not an offline error", err)
	}
}

func TestAskTriesAFailedProviderOneMoreTime(t *testing.T) {
	ctx := tests.New(t).Context()
	asked := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if asked++; asked == 1 {
			http.Error(w, `{"error":{"message":"bad gateway"}}`, http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "data: %s\n\ndata: [DONE]\n\n", word("Hello"))
	}))
	t.Cleanup(srv.Close)
	cfg := tutor.Config{BaseURL: srv.URL, APIKey: "test-key", Model: "m"}
	text, _, err := tutor.Ask(ctx, cfg.Agent(tutor.AgentTutor, tutor.Call{}).Prompt("Hi"), nil)
	if err != nil || text != "Hello" || asked != 2 {
		t.Errorf("Ask = %q %v after %d requests", text, err, asked)
	}
}
