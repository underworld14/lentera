package tests

import (
	"context"
	"errors"
	"net"

	"go.laravel.com/ai"
	"go.laravel.com/aitest"

	"app/services"
	"app/tutor"
)

// FakeAI sets up the tutor and the generator, and fakes every AI call.
func FakeAI(client interface{ Context() context.Context }) *aitest.Fake {
	svc := services.From(client.Context())
	svc.Tutor = tutor.Config{BaseURL: "http://127.0.0.1:1", APIKey: "test", Model: "test/model"}
	svc.Generator = svc.Tutor
	return aitest.New(client)
}

// Offline is the error of a provider that cannot be reached.
func Offline() error {
	return &ai.ProviderError{Provider: "openai-compatible", Message: "dial tcp: connection refused",
		Err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}}
}
