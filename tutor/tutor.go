// Package tutor asks an OpenAI-compatible provider (OpenRouter by default)
// with Laravel AI. It turns the LLM_* settings into an agent, and gives the
// same rules for errors and tokens to each caller.
package tutor

import (
	"cmp"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"go.laravel.com/ai"
)

// Agent names. Tests give replies to an agent by its name.
const (
	AgentTutor     = "tutor"
	AgentGenerator = "practice-generator"
	AgentGrader    = "practice-grader"
)

// Usage counts the tokens of one answer. Cost is in US dollars. It is 0
// when the provider does not send it.
type Usage struct {
	PromptTokens     int64   `json:"promptTokens"`
	CompletionTokens int64   `json:"completionTokens"`
	Cost             float64 `json:"cost,omitzero"`
}

// Total returns the sum of prompt and completion tokens.
func (u Usage) Total() int64 { return u.PromptTokens + u.CompletionTokens }

// Plus adds the counts of two answers.
func (u Usage) Plus(o Usage) Usage {
	return Usage{PromptTokens: u.PromptTokens + o.PromptTokens, CompletionTokens: u.CompletionTokens + o.CompletionTokens, Cost: u.Cost + o.Cost}
}

// ErrNotConfigured tells that LLM_API_KEY or LLM_MODEL is not set.
var ErrNotConfigured = errors.New("tutor: LLM_API_KEY and LLM_MODEL must be set")

// ErrOffline tells that the provider cannot be reached, for example when
// the learner studies with no internet.
var ErrOffline = errors.New("tutor: the provider is not reachable")

// ErrCutOff tells that the answer stopped at MaxTokens. A reasoning model
// can use all of them on reasoning, so the text can be empty or partial.
var ErrCutOff = errors.New("tutor: the answer reached the token limit")

// Config holds the provider settings. They come from the server env only.
type Config struct {
	BaseURL string
	APIKey  string
	Model   string
	// ReasoningEffort is sent as reasoning_effort when it is set. A model
	// that must reason (Muse Ember) can use all MaxTokens on reasoning
	// and give an empty answer unless the effort is low.
	ReasoningEffort string
	// FallbackModels are tried in order when Model fails, for example when
	// a free model is rate limited. OpenRouter does this with "models".
	FallbackModels []string
}

// Call holds the settings of one kind of request.
type Call struct {
	MaxTokens int
	// Effort is the reasoning effort of this request, such as "medium" for
	// a hard task. Empty uses Config.ReasoningEffort. An effort is sent only
	// when Config.ReasoningEffort is set, because a model with no reasoning
	// can refuse the parameter.
	Effort string
	// JSON asks for one JSON object as the answer.
	JSON bool
	// Cost asks OpenRouter for the cost of the answer (usage accounting).
	// Usage.Cost then has it.
	Cost bool
}

// Ready tells if the config has a key and a model. It does not call the
// provider, so a ready config can still be offline.
func (c Config) Ready() bool { return c.APIKey != "" && c.Model != "" }

func (c Config) base() string {
	return strings.TrimRight(cmp.Or(c.BaseURL, "https://api.openai.com/v1"), "/")
}

// Agent returns an agent that asks the provider of the config. A run of a
// config that is not ready stops with ErrNotConfigured before the request.
func (c Config) Agent(name string, call Call) ai.Definition[string] {
	target := ai.OpenAICompatible(c.base(), c.APIKey).WithModel(ai.ModelID(c.Model))
	agent := ai.Agent(name).
		// The same provider twice is one retry, for example after a 502. It
		// is only one: with no internet, the learner sees "Offline" fast.
		Failover(target, target).
		// Every request asks for it, so OpenRouter uses only providers that
		// support the parameters of the request, such as max tokens.
		Option("provider", map[string]any{"require_parameters": true}).
		OnStart(func(context.Context, ai.StartInfo) error {
			if !c.Ready() {
				return ErrNotConfigured
			}
			return nil
		})
	if call.MaxTokens > 0 {
		agent = agent.MaxOutputTokens(call.MaxTokens)
	}
	if c.ReasoningEffort != "" {
		// Reasoning() has no effect on an OpenAI-compatible provider.
		agent = agent.Option("reasoning_effort", cmp.Or(call.Effort, c.ReasoningEffort))
	}
	if len(c.FallbackModels) > 0 {
		agent = agent.Option("models", append([]string{c.Model}, c.FallbackModels...))
	}
	if call.JSON {
		agent = agent.Option("response_format", map[string]any{"type": "json_object"})
	}
	if call.Cost {
		agent = agent.Option("usage", map[string]any{"include": true})
	}
	return agent
}

// Ask runs one turn and returns the whole answer. It gives each event to
// each, which can be nil. An error of each stops the answer and returns.
//
// An answer that failed or stopped early returns its partial text. When the
// provider sends no usage, Usage has an estimate: four characters are about
// one token. When the provider was not reached (ErrOffline,
// ErrNotConfigured), Usage is zero.
func Ask(ctx context.Context, turn ai.Pending[string], each func(ai.StreamEvent[string]) error) (string, Usage, error) {
	var answer strings.Builder
	var res *ai.Response[string]
	prompt := 0
	turn = turn.OnStepStart(func(_ context.Context, step *ai.PendingStep) error {
		prompt = len(step.Instructions)
		for _, m := range step.Messages {
			prompt += len(m.Text())
		}
		return nil
	})
	estimate := func() Usage {
		return Usage{PromptTokens: int64((prompt + 3) / 4), CompletionTokens: int64((answer.Len() + 3) / 4)}
	}

	for ev, err := range turn.Stream(ctx).Events() {
		if err != nil {
			err = classify(ctx, err)
			if errors.Is(err, ErrOffline) || errors.Is(err, ErrNotConfigured) {
				return answer.String(), Usage{}, err
			}
			return answer.String(), estimate(), err
		}
		if ev.Kind == ai.StreamEventTextDelta {
			answer.WriteString(ev.Delta)
		}
		if ev.Response != nil {
			res = ev.Response
		}
		if each != nil {
			if err := each(ev); err != nil {
				return answer.String(), estimate(), err
			}
		}
	}
	if res == nil {
		// The stream ends with no event when the context ends.
		return answer.String(), estimate(), cmp.Or(ctx.Err(), ai.ErrCancelled)
	}
	usage := usageOf(res)
	if usage.Total() == 0 {
		usage = estimate()
	}
	if res.FinishReason == ai.FinishLength {
		return answer.String(), usage, ErrCutOff
	}
	return answer.String(), usage, nil
}

// usageOf sums the tokens of the steps, and the cost that OpenRouter adds
// to the usage object.
func usageOf(res *ai.Response[string]) Usage {
	usage := Usage{PromptTokens: int64(res.Usage.InputTokens), CompletionTokens: int64(res.Usage.OutputTokens)}
	for _, step := range res.Steps {
		var raw struct {
			Cost float64 `json:"cost"`
		}
		if len(step.RawUsage) > 0 && json.Unmarshal(step.RawUsage, &raw) == nil {
			usage.Cost += raw.Cost
		}
	}
	return usage
}

// classify wraps network errors with ErrOffline. An error from the provider
// API, such as a wrong key, is not an offline error, and neither is a
// context that ended.
func classify(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	if _, ok := errors.AsType[net.Error](err); ok {
		return fmt.Errorf("%w: %w", ErrOffline, err)
	}
	return err
}

// reachableFor is how long one Reachable result stays valid.
const reachableFor = 15 * time.Second

type probe struct {
	at        time.Time
	reachable bool
}

var (
	probesMu sync.Mutex
	probes   = map[string]probe{}
)

// Reachable tells if the provider host accepts a TCP connection. When a
// proxy is set for the base URL, it dials the proxy. It sends no request,
// so it costs nothing. The result stays valid for 15 seconds.
func (c Config) Reachable(ctx context.Context) bool {
	base := c.base()
	probesMu.Lock()
	defer probesMu.Unlock()
	if p, ok := probes[base]; ok && time.Since(p.at) < reachableFor {
		return p.reachable
	}
	reachable := dial(ctx, base)
	probes[base] = probe{at: time.Now(), reachable: reachable}
	return reachable
}

func dial(ctx context.Context, base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" {
		return false
	}
	target := u
	if proxy, err := http.ProxyFromEnvironment(&http.Request{URL: u}); err == nil && proxy != nil {
		target = proxy
	}
	host := target.Host
	if target.Port() == "" {
		port := "443"
		if target.Scheme == "http" {
			port = "80"
		}
		host = net.JoinHostPort(target.Hostname(), port)
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "tcp", host)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}
