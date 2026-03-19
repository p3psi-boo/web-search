package multisearch

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"sync"

	"web-search/internal/api"
)

// Searcher matches the server.Searcher contract (structural typing).
type Searcher interface {
	Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error)
}

// Multi runs multiple upstream searchers and merges their results.
//
// Behavior:
//   - All searchers are executed in parallel.
//   - Mode "full" (default) waits for all searchers, returns partial results if
//     at least one succeeds, and ignores failures via OnError.
//   - Mode "fast" returns as soon as the first searcher succeeds and cancels the
//     shared context for slower providers.
//   - If all searchers fail, an error is returned.
//   - Results are deduplicated by normalized URL, keeping the first occurrence.
//   - If MaxResults > 0, results are truncated.
type Multi struct {
	searchers  []Searcher
	maxResults int
	onError    func(error)
}

type Option func(*Multi)

func WithMaxResults(n int) Option {
	return func(m *Multi) { m.maxResults = n }
}

func WithOnError(fn func(error)) Option {
	return func(m *Multi) { m.onError = fn }
}

func New(searchers []Searcher, opts ...Option) (*Multi, error) {
	if len(searchers) == 0 {
		return nil, fmt.Errorf("at least one searcher is required")
	}
	m := &Multi{searchers: append([]Searcher(nil), searchers...)}
	for _, opt := range opts {
		opt(m)
	}
	return m, nil
}

func (m *Multi) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "fast" {
		return m.searchFast(ctx, req)
	}
	return m.searchFull(ctx, req)
}

func (m *Multi) searchFull(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	type res struct {
		idx     int
		results []api.Result
		err     error
	}

	ch := make(chan res, len(m.searchers))
	var wg sync.WaitGroup
	wg.Add(len(m.searchers))
	for i, s := range m.searchers {
		go func(idx int, s Searcher) {
			defer wg.Done()
			r, err := s.Search(ctx, req)
			ch <- res{idx: idx, results: r, err: err}
		}(i, s)
	}

	wg.Wait()
	close(ch)

	parts := make([]res, 0, len(m.searchers))
	for v := range ch {
		parts = append(parts, v)
	}
	sort.Slice(parts, func(i, j int) bool { return parts[i].idx < parts[j].idx })

	all := make([]api.Result, 0, 32)
	errCount := 0
	for _, v := range parts {
		if v.err != nil {
			errCount++
			if m.onError != nil {
				m.onError(v.err)
			}
			continue
		}
		all = append(all, v.results...)
	}

	if errCount == len(m.searchers) {
		return nil, fmt.Errorf("all upstream searchers failed")
	}
	return m.finalize(all), nil
}

func (m *Multi) searchFast(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	type res struct {
		results []api.Result
		err     error
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	ch := make(chan res, len(m.searchers))
	for _, s := range m.searchers {
		go func(s Searcher) {
			r, err := s.Search(ctx, req)
			ch <- res{results: r, err: err}
		}(s)
	}

	errCount := 0
	for i := 0; i < len(m.searchers); i++ {
		v := <-ch
		if v.err != nil {
			errCount++
			if m.onError != nil {
				m.onError(v.err)
			}
			continue
		}
		cancel()
		return m.finalize(v.results), nil
	}

	if errCount == len(m.searchers) {
		return nil, fmt.Errorf("all upstream searchers failed")
	}
	return nil, fmt.Errorf("all upstream searchers failed")
}

func (m *Multi) finalize(all []api.Result) []api.Result {
	deduped := dedupeByURL(all)
	if m.maxResults > 0 && len(deduped) > m.maxResults {
		deduped = deduped[:m.maxResults]
	}
	return deduped
}

func dedupeByURL(in []api.Result) []api.Result {
	seen := make(map[string]int, len(in))
	out := make([]api.Result, 0, len(in))
	for _, r := range in {
		n := normalizeURL(r.URL)
		if n == "" {
			continue
		}
		if idx, ok := seen[n]; ok {
			// Merge missing fields into the first occurrence.
			if strings.TrimSpace(out[idx].Title) == "" && strings.TrimSpace(r.Title) != "" {
				out[idx].Title = r.Title
			}
			if strings.TrimSpace(out[idx].Snippet) == "" && strings.TrimSpace(r.Snippet) != "" {
				out[idx].Snippet = r.Snippet
			}
			if strings.TrimSpace(out[idx].Source) == "" && strings.TrimSpace(r.Source) != "" {
				out[idx].Source = r.Source
			}
			continue
		}
		seen[n] = len(out)
		out = append(out, r)
	}
	return out
}

func normalizeURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}

	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimRight(raw, "/")
	}

	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)

	q := u.Query()
	for k := range q {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "utm_") || lk == "spm" || lk == "from" || lk == "source" {
			q.Del(k)
		}
	}
	if len(q) > 0 {
		keys := make([]string, 0, len(q))
		for k := range q {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		stable := url.Values{}
		for _, k := range keys {
			vals := q[k]
			stable[k] = vals
		}
		u.RawQuery = stable.Encode()
	} else {
		u.RawQuery = ""
	}

	u.Path = strings.TrimRight(u.Path, "/")
	return u.String()
}
