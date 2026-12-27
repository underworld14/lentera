package practice_test

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"

	"app/models"
	"app/practice"
	"app/runner"
	"app/services"
	"app/tests"
	"app/tutor"
)

func TestTheMedianLatencyOfATrial(t *testing.T) {
	odd := practice.Trial{Latencies: []time.Duration{3 * time.Second, time.Second, 2 * time.Second}}
	even := practice.Trial{Latencies: []time.Duration{4 * time.Second, time.Second, 2 * time.Second, 3 * time.Second}}
	if odd.MedianLatency() != 2*time.Second || even.MedianLatency() != 2500*time.Millisecond {
		t.Errorf("median = %v and %v", odd.MedianLatency(), even.MedianLatency())
	}
	if (practice.Trial{}).MedianLatency() != 0 || (practice.Trial{}).PassRate() != 0 {
		t.Error("an empty trial has a median or a pass rate")
	}
}

func TestATrialUsesThePriceTableWhenTheProviderSendsNoCost(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	mixes := []models.GenerationMix{{Concept: "basics"}, {Concept: "loops"}}
	llm := tests.FakeAI(client).RespondFunc(func(aitest.RecordedRequest) (aitest.Reply, error) {
		return aitest.Text("not json").WithUsage(ai.Usage{InputTokens: 1000, OutputTokens: 500}), nil
	})
	c := practice.Candidate{Name: "cheap", Model: "acme/cheap", LLM: services.From(ctx).Generator, Price: &practice.Price{Prompt: 1, Completion: 2}}

	trial, err := practice.TryCandidate(ctx, c, &runner.Fake{}, mixes, "go")
	if err != nil {
		t.Fatal(err)
	}
	if trial.Requests != 2 || trial.Verified != 0 || trial.Rejects[practice.RejectBadJSON] != 2 ||
		trial.CostSource() != practice.CostFromPrices || math.Abs(trial.Cost-0.004) > 1e-9 {
		t.Errorf("trial = %+v, source %s", trial, trial.CostSource())
	}
	if _, ok := trial.CostPerVerified(); ok {
		t.Error("a cost per verified problem without a verified problem")
	}
	for i, req := range llm.Requests() {
		if req.Request.ProviderOptions["response_format"] == nil || req.Request.ProviderOptions["usage"] == nil || !strings.Contains(req.LastUserText(), "Concept: "+mixes[i].Concept) {
			t.Errorf("request %d = %+v", i, req)
		}
	}

	c.Price = nil
	if trial, _ := practice.TryCandidate(ctx, c, &runner.Fake{}, mixes, "go"); trial.CostSource() != practice.CostUnknown {
		t.Errorf("source without a price = %s", trial.CostSource())
	}

	failure := aitest.Fail(errors.New("no such model"))
	llm.For(tutor.AgentGenerator, failure, failure)
	if trial, err := practice.TryCandidate(ctx, c, &runner.Fake{}, mixes, "go"); err != nil || trial.Rejects[practice.RejectLLMError] != 2 {
		t.Errorf("provider error: trial = %+v, err = %v", trial, err)
	}
	llm.For(tutor.AgentGenerator, aitest.Fail(tests.Offline()))
	if _, err := practice.TryCandidate(ctx, c, &runner.Fake{}, mixes, "go"); err == nil || !strings.Contains(err.Error(), "cheap (acme/cheap)") {
		t.Errorf("offline error = %v", err)
	}
}
