package metaso

import (
	"context"
	"fmt"
	"strings"
	"sync/atomic"

	"web-search/internal/api"
)

// Pool is a Metaso searcher backed by multiple API keys.
//
// It uses a round-robin strategy per request, and will fail over to other keys
// if the chosen key errors.
type Pool struct {
	clients []*Client
	next    uint64
}

func NewPool(keys []string, baseURL string, opts ...Option) (*Pool, error) {
	clean := make([]string, 0, len(keys))
	seen := map[string]bool{}
	for _, k := range keys {
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		if seen[k] {
			continue
		}
		seen[k] = true
		clean = append(clean, k)
	}
	if len(clean) == 0 {
		return nil, fmt.Errorf("at least one metaso api key is required")
	}

	clients := make([]*Client, 0, len(clean))
	for _, k := range clean {
		c, err := New(k, baseURL, opts...)
		if err != nil {
			return nil, err
		}
		clients = append(clients, c)
	}

	return &Pool{clients: clients}, nil
}

func (p *Pool) Search(ctx context.Context, req api.SearchRequest) ([]api.Result, error) {
	if len(p.clients) == 0 {
		return nil, fmt.Errorf("metaso pool has no clients")
	}

	start := int(atomic.AddUint64(&p.next, 1)-1) % len(p.clients)
	var lastErr error
	for i := 0; i < len(p.clients); i++ {
		idx := (start + i) % len(p.clients)
		res, err := p.clients[idx].Search(ctx, req)
		if err == nil {
			return res, nil
		}
		lastErr = err
	}
	return nil, lastErr
}
