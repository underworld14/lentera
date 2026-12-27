// Package tutor talks to an OpenAI-compatible chat API (OpenRouter by
// default) and streams the answer. Handlers use the small Tutor interface,
// so another client (for example Eino) can replace this one later.
package tutor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"iter"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/openai/openai-go/v4"
	"github.com/openai/openai-go/v4/option"
	"github.com/openai/openai-go/v4/shared"
)

// Tutor streams one answer.
type Tutor interface {
	Stream(ctx context.Context, req Request) iter.Seq2[Chunk, error]
}

// Role tells who wrote a message.
type Role string

const (
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one turn of the conversation.
type Message struct {
	Role    Role
	Content string
}

// Request is one question with its context.
type Request struct {
	System    string
	Messages  []Message
	MaxTokens int64
	// JSON asks for one JSON object as the answer.
	JSON bool
	// Cost asks OpenRouter for the cost of the answer (usage accounting).
	// Usage.Cost then has it.
	Cost bool
	// Effort is the reasoning effort of this request, such as "medium" for
	// a hard task. Empty uses Config.ReasoningEffort. The client sends an
	// effort only when Config.ReasoningEffort is set, because a model with
	// no reasoning can refuse the parameter.
	Effort string
}

// Chunk is one piece of the answer. The last chunk can carry Usage only.
type Chunk struct {
	Text  string
	Usage *Usage
}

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

// Client is the openai-go implementation of Tutor.
type Client struct {
	model     string
	effort    string
	fallbacks []string
	base      string
	client    openai.Client
	ready     bool

	mu        sync.Mutex
	checkedAt time.Time
	reachable bool
}

// NewClient builds a client. It does not call the provider. A client with
// no key or model returns ErrNotConfigured from Stream.
func NewClient(cfg Config) *Client {
	// One retry only: with no internet, the learner sees "Offline" fast.
	opts := []option.RequestOption{option.WithAPIKey(cfg.APIKey), option.WithMaxRetries(1)}
	if cfg.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(strings.TrimRight(cfg.BaseURL, "/")+"/"))
		if isLoopbackHTTP(cfg.BaseURL) {
			// A local model server (llama.cpp, Ollama) has no TLS. The SDK
			// sends the key over plain HTTP only to a loopback address.
			opts = append(opts, option.WithUnsafeAllowHTTP())
		}
	}
	base := cfg.BaseURL
	if base == "" {
		base = "https://api.openai.com/v1"
	}
	return &Client{
		model:     cfg.Model,
		effort:    cfg.ReasoningEffort,
		fallbacks: cfg.FallbackModels,
		base:      base,
		client:    openai.NewClient(opts...),
		ready:     cfg.APIKey != "" && cfg.Model != "",
	}
}

// Stream sends the request and yields each piece of text as it arrives.
func (c *Client) Stream(ctx context.Context, req Request) iter.Seq2[Chunk, error] {
	return func(yield func(Chunk, error) bool) {
		if !c.ready {
			yield(Chunk{}, ErrNotConfigured)
			return
		}
		// Every request asks for it, so OpenRouter uses only providers that
		// support the parameters of the request, such as max tokens.
		opts := []option.RequestOption{option.WithJSONSet("provider.require_parameters", true)}
		if req.Cost {
			opts = append(opts, option.WithJSONSet("usage.include", true))
		}
		if len(c.fallbacks) > 0 {
			opts = append(opts, option.WithJSONSet("models", append([]string{c.model}, c.fallbacks...)))
		}
		stream := c.client.Chat.Completions.NewStreaming(ctx, c.params(req), opts...)
		defer func() { _ = stream.Close() }()

		cut := false
		for stream.Next() {
			chunk := stream.Current()
			for _, choice := range chunk.Choices {
				if choice.FinishReason == "length" {
					cut = true
				}
				if choice.Delta.Content != "" && !yield(Chunk{Text: choice.Delta.Content}, nil) {
					return
				}
			}
			if u := chunk.Usage; u.TotalTokens > 0 {
				usage := Usage{PromptTokens: u.PromptTokens, CompletionTokens: u.CompletionTokens, Cost: costOf(u.RawJSON())}
				if !yield(Chunk{Usage: &usage}, nil) {
					return
				}
			}
		}
		if err := stream.Err(); err != nil {
			yield(Chunk{}, classify(ctx, err))
		} else if cut {
			yield(Chunk{}, ErrCutOff)
		}
	}
}

// costOf reads the cost that OpenRouter adds to the usage object.
func costOf(raw string) float64 {
	var u struct {
		Cost float64 `json:"cost"`
	}
	if raw == "" || json.Unmarshal([]byte(raw), &u) != nil {
		return 0
	}
	return u.Cost
}

// classify wraps network errors with ErrOffline. An error from the provider
// API, such as a wrong key, is not an offline error.
func classify(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}
	var apiErr *openai.Error
	if errors.As(err, &apiErr) {
		return err
	}
	var netErr net.Error
	var opErr *net.OpError
	var dnsErr *net.DNSError
	if errors.As(err, &opErr) || errors.As(err, &dnsErr) || errors.As(err, &netErr) {
		return fmt.Errorf("%w: %w", ErrOffline, err)
	}
	return err
}

func isLoopbackHTTP(base string) bool {
	u, err := url.Parse(base)
	if err != nil || u.Scheme != "http" {
		return false
	}
	if u.Hostname() == "localhost" {
		return true
	}
	ip := net.ParseIP(u.Hostname())
	return ip != nil && ip.IsLoopback()
}

func (c *Client) params(req Request) openai.ChatCompletionNewParams {
	var messages []openai.ChatCompletionMessageParamUnion
	if req.System != "" {
		messages = append(messages, openai.SystemMessage(req.System))
	}
	for _, m := range req.Messages {
		if m.Role == RoleAssistant {
			messages = append(messages, openai.AssistantMessage(m.Content))
		} else {
			messages = append(messages, openai.UserMessage(m.Content))
		}
	}
	params := openai.ChatCompletionNewParams{
		Model:         c.model,
		Messages:      messages,
		StreamOptions: openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
	}
	if req.MaxTokens > 0 {
		params.MaxCompletionTokens = openai.Int(req.MaxTokens)
	}
	if c.effort != "" {
		effort := c.effort
		if req.Effort != "" {
			effort = req.Effort
		}
		params.ReasoningEffort = shared.ReasoningEffort(effort)
	}
	if req.JSON {
		params.ResponseFormat = openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONObject: &shared.ResponseFormatJSONObjectParam{},
		}
	}
	return params
}

// Complete reads the whole answer of a request. When the provider sends no
// usage, Usage has an estimate: four characters are about one token. When
// the provider was not reached (ErrOffline, ErrNotConfigured), Usage is zero.
func Complete(ctx context.Context, t Tutor, req Request) (string, Usage, error) {
	var answer strings.Builder
	var usage *Usage
	for chunk, err := range t.Stream(ctx, req) {
		if errors.Is(err, ErrOffline) || errors.Is(err, ErrNotConfigured) {
			return answer.String(), Usage{}, err
		}
		if err != nil {
			return answer.String(), estimate(req, answer.String(), usage), err
		}
		answer.WriteString(chunk.Text)
		if chunk.Usage != nil {
			usage = chunk.Usage
		}
	}
	return answer.String(), estimate(req, answer.String(), usage), nil
}

func estimate(req Request, answer string, usage *Usage) Usage {
	if usage != nil {
		return *usage
	}
	prompt := len(req.System)
	for _, m := range req.Messages {
		prompt += len(m.Content)
	}
	return Usage{PromptTokens: int64((prompt + 3) / 4), CompletionTokens: int64((len(answer) + 3) / 4)}
}

// Ready tells if the client has a key and a model. It does not call the
// provider, so a ready client can still be offline.
func (c *Client) Ready() bool { return c.ready }

// reachableFor is how long one Reachable result stays valid.
const reachableFor = 15 * time.Second

// Reachable tells if the provider host accepts a TCP connection. When a
// proxy is set for the base URL, it dials the proxy. It sends no request,
// so it costs nothing. The result stays valid for 15 seconds.
func (c *Client) Reachable(ctx context.Context) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.checkedAt.IsZero() && time.Since(c.checkedAt) < reachableFor {
		return c.reachable
	}
	c.reachable = dial(ctx, c.base)
	c.checkedAt = time.Now()
	return c.reachable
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

// Reachable tells if t can reach its provider now. A Tutor that does not
// tell, such as a test fake, is reachable.
func Reachable(ctx context.Context, t Tutor) bool {
	if t == nil {
		return false
	}
	r, ok := t.(interface{ Reachable(context.Context) bool })
	return !ok || r.Reachable(ctx)
}

// Ready tells if t can send requests. A Tutor that does not tell, such as
// a test fake, is ready.
func Ready(t Tutor) bool {
	if t == nil {
		return false
	}
	r, ok := t.(interface{ Ready() bool })
	return !ok || r.Ready()
}
