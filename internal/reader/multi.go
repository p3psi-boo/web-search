package reader

import (
	"context"
	"fmt"
	"math/rand"
)

// Fetcher can fetch markdown/plain text for a URL.
type Fetcher interface {
	Read(ctx context.Context, targetURL string) ([]byte, error)
}

// Multi tries multiple reader backends starting from a random provider and
// fails over through the rest until one succeeds.
type Multi struct {
	readers []Fetcher
	choose  func(int) int
}

func NewMulti(readers ...Fetcher) *Multi {
	return newMultiWithChooser(rand.Intn, readers...)
}

func newMultiWithChooser(choose func(int) int, readers ...Fetcher) *Multi {
	clean := make([]Fetcher, 0, len(readers))
	for _, r := range readers {
		if r != nil {
			clean = append(clean, r)
		}
	}
	if choose == nil {
		choose = rand.Intn
	}
	return &Multi{readers: clean, choose: choose}
}

func (m *Multi) Read(ctx context.Context, targetURL string) ([]byte, error) {
	var lastErr error
	for _, r := range m.readerOrder() {
		body, err := r.Read(ctx, targetURL)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("no reader providers configured")
}

func (m *Multi) readerOrder() []Fetcher {
	if len(m.readers) == 0 {
		return nil
	}
	start := 0
	if m.choose != nil {
		start = m.choose(len(m.readers))
	}
	if start < 0 {
		start = 0
	}
	start = start % len(m.readers)

	order := make([]Fetcher, 0, len(m.readers))
	for i := 0; i < len(m.readers); i++ {
		order = append(order, m.readers[(start+i)%len(m.readers)])
	}
	return order
}
