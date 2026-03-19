package reader

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type stubFetcher struct {
	name string
	body []byte
	err  error
}

func (s stubFetcher) Read(ctx context.Context, targetURL string) ([]byte, error) {
	if s.err != nil {
		return nil, s.err
	}
	return s.body, nil
}

func TestMulti_UsesRandomStartingReaderWithFailover(t *testing.T) {
	m := newMultiWithChooser(func(n int) int { return 1 },
		stubFetcher{name: "first", body: []byte("first")},
		stubFetcher{name: "second", err: errors.New("boom")},
	)

	body, err := m.Read(context.Background(), "https://example.com")
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if string(body) != "first" {
		t.Fatalf("unexpected body: %q", string(body))
	}
}

func TestMulti_ReaderOrderStartsAtChosenIndex(t *testing.T) {
	first := stubFetcher{name: "first"}
	second := stubFetcher{name: "second"}
	third := stubFetcher{name: "third"}
	m := newMultiWithChooser(func(n int) int { return 2 }, first, second, third)

	order := m.readerOrder()
	got := make([]string, 0, len(order))
	for _, r := range order {
		got = append(got, r.(stubFetcher).name)
	}
	want := []string{"third", "first", "second"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected reader order: got %#v want %#v", got, want)
	}
}

func TestMulti_ErrorsWhenEmpty(t *testing.T) {
	m := NewMulti()
	if _, err := m.Read(context.Background(), "https://example.com"); err == nil {
		t.Fatalf("expected error")
	}
}
