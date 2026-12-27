package practice_test

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"app/models"
	"app/practice"
	"app/runner"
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
	ctx := context.Background()
	mixes := []models.GenerationMix{{Concept: "basics"}, {Concept: "loops"}}
	llm := &tutor.Fake{Chunks: []string{"not json"}, Usage: tutor.Usage{PromptTokens: 1000, CompletionTokens: 500}}
	c := practice.Candidate{Name: "cheap", Model: "acme/cheap", LLM: llm, Price: &practice.Price{Prompt: 1, Completion: 2}}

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
		if !req.JSON || !req.Cost || !strings.Contains(req.Messages[0].Content, "Concept: "+mixes[i].Concept) {
			t.Errorf("request %d = %+v", i, req)
		}
	}

	c.Price = nil
	if trial, _ := practice.TryCandidate(ctx, c, &runner.Fake{}, mixes, "go"); trial.CostSource() != practice.CostUnknown {
		t.Errorf("source without a price = %s", trial.CostSource())
	}

	c.LLM = &tutor.Fake{Err: errors.New("no such model")}
	if trial, err := practice.TryCandidate(ctx, c, &runner.Fake{}, mixes, "go"); err != nil || trial.Rejects[practice.RejectLLMError] != 2 {
		t.Errorf("provider error: trial = %+v, err = %v", trial, err)
	}
	c.LLM = &tutor.Fake{Err: fmt.Errorf("%w: dial tcp", tutor.ErrOffline)}
	if _, err := practice.TryCandidate(ctx, c, &runner.Fake{}, mixes, "go"); err == nil || !strings.Contains(err.Error(), "cheap (acme/cheap)") {
		t.Errorf("offline error = %v", err)
	}
}
