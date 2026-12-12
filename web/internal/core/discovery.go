package core

import (
	"context"
	"sort"
	"sync"
	"time"
)

// Window is how long a discovery is believed. Long enough that browsing does not
// re-query on every page, short enough that a revocation is noticed while the
// person is still looking at the menu.
const Window = 5 * time.Minute

// Discovery is the answer the menu is built from: which projects this person is in,
// and which of those the cluster says they may read. It is not a permission list —
// writes are authorised live, every time.
type Discovery struct {
	// Projects is the namespaces the person belongs to and may read, sorted.
	Projects []string
	At       time.Time
}

// Discover resolves one person's memberships.
//
// The directory is read once with the server's identity; every membership is then
// put to the cluster with the person's. A namespace they may not read is dropped,
// which is what keeps an over-broad read from becoming an over-broad answer.
func Discover(ctx context.Context, s Session, dir Directory, authz Authorizer, cache Cache, clk Clock) (Discovery, error) {
	// no session id, no cache. An empty key is shared by everyone, which is how one
	// person's projects end up in another's menu.
	key := ""
	if s.ID != "" {
		key = "discovery:" + s.ID
		if d, ok := cache.Get(key); ok && clk.Now().Sub(d.At) < Window {
			return d, nil
		}
	}

	members, err := dir.Members(ctx)
	if err != nil {
		return Discovery{}, err
	}

	seen := map[string]bool{}
	projects := make([]string, 0, len(members))
	for _, m := range members {
		if m.Email != s.Email || seen[m.Namespace] {
			continue
		}
		seen[m.Namespace] = true
		allowed, err := authz.CanRead(ctx, s, m.Namespace)
		if err != nil {
			return Discovery{}, err
		}
		if allowed {
			projects = append(projects, m.Namespace)
		}
	}
	sort.Strings(projects)

	d := Discovery{Projects: projects, At: clk.Now()}
	if key != "" {
		cache.Set(key, d, d.At)
	}
	return d, nil
}

// MemoryCache is the process-local cache. It is bounded by the number of live
// sessions, and a restart empties it — which is the right trade for data that must
// never be stale by more than Window.
type MemoryCache struct {
	mu      sync.Mutex
	entries map[string]Discovery
}

// NewMemoryCache returns an empty cache.
func NewMemoryCache() *MemoryCache {
	return &MemoryCache{entries: map[string]Discovery{}}
}

// Get returns a cached discovery.
func (c *MemoryCache) Get(key string) (Discovery, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.entries[key]
	return d, ok
}

// Set stores a discovery, stamped with when it was made.
func (c *MemoryCache) Set(key string, d Discovery, _ time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries[key] = d
}

// Drop forgets a session's discovery. Called on logout, so one person's projects do
// not outlive their session in the process.
func (c *MemoryCache) Drop(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, key)
}
