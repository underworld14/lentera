package tutor

import (
	"context"
	"iter"
	"sync"
)

// Fake is a Tutor for tests. It yields Chunks, then Usage, then Err, in
// the order of a real stream.
type Fake struct {
	Chunks []string
	Usage  Usage
	Err    error

	mu       sync.Mutex
	requests []Request
}

// Stream records the request and yields the canned answer.
func (f *Fake) Stream(ctx context.Context, req Request) iter.Seq2[Chunk, error] {
	f.mu.Lock()
	f.requests = append(f.requests, req)
	f.mu.Unlock()
	return func(yield func(Chunk, error) bool) {
		for _, text := range f.Chunks {
			if !yield(Chunk{Text: text}, nil) {
				return
			}
		}
		if f.Usage.Total() > 0 && !yield(Chunk{Usage: &f.Usage}, nil) {
			return
		}
		if f.Err != nil {
			yield(Chunk{}, f.Err)
		}
	}
}

// Requests returns the requests that Stream got.
func (f *Fake) Requests() []Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Request(nil), f.requests...)
}
