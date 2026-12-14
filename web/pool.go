package web

import (
	"context"
	"errors"
	"log"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Emil-02/gh-spruce/internal/gh"
)

// ErrNoTokens means the server has no GitHub token configured.
var ErrNoTokens = errors.New("no GitHub token configured")

// ErrRateLimited means every token is out of quota.
var ErrRateLimited = errors.New("GitHub API rate limit reached, try again later")

// ErrTokenRejected means GitHub rejected every configured token (HTTP 401),
// usually because it expired or was revoked.
var ErrTokenRejected = errors.New("server token rejected by GitHub")

// rejectedRest is how long a rejected token is skipped before it is tried
// again, so a token replaced on the platform without a restart recovers.
const rejectedRest = 5 * time.Minute

// pool rotates requests over several tokens and rests exhausted or rejected ones.
type pool struct {
	clients  []*gh.Client
	next     atomic.Uint64
	mu       sync.Mutex
	resting  map[int]time.Time
	rejected map[int]bool
	now      func() time.Time
}

func newPool(tokens []string, transport http.RoundTripper, now func() time.Time) (*pool, error) {
	p := &pool{resting: map[int]time.Time{}, rejected: map[int]bool{}, now: now}
	for _, t := range tokens {
		c, err := gh.New(gh.Options{Host: "github.com", Token: t, Transport: transport})
		if err != nil {
			return nil, err
		}
		p.clients = append(p.clients, c)
	}
	return p, nil
}

func (p *pool) available(i int) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	until, ok := p.resting[i]
	return !ok || p.now().After(until)
}

func (p *pool) rest(i int) {
	p.mu.Lock()
	p.resting[i] = p.now().Add(10 * time.Minute)
	p.mu.Unlock()
}

// reject marks token i as rejected and logs it once per transition.
func (p *pool) reject(i int) {
	p.mu.Lock()
	p.resting[i] = p.now().Add(rejectedRest)
	first := !p.rejected[i]
	p.rejected[i] = true
	p.mu.Unlock()
	if first {
		log.Printf("gh-spruce web: GitHub rejected token #%d (HTTP 401); it has probably expired or been revoked", i+1)
	}
}

func (p *pool) accept(i int) {
	p.mu.Lock()
	recovered := p.rejected[i]
	delete(p.rejected, i)
	p.mu.Unlock()
	if recovered {
		log.Printf("gh-spruce web: token #%d works again", i+1)
	}
}

// Rejected returns how many tokens GitHub has rejected so far.
func (p *pool) Rejected() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.rejected)
}

// Check asks GitHub whether every token is still accepted. /rate_limit does
// not count against the quota.
func (p *pool) Check(ctx context.Context) (ok, rejected int) {
	for i, c := range p.clients {
		var v struct{}
		err := c.Get(ctx, "rate_limit", &v)
		switch {
		case gh.Status(err) == http.StatusUnauthorized:
			p.reject(i)
			rejected++
		case err == nil:
			p.accept(i)
			ok++
		}
	}
	return ok, rejected
}

// Do runs fn with the next available client, moving on when a token is rate limited.
func (p *pool) Do(ctx context.Context, fn func(*gh.Client) error) error {
	n := len(p.clients)
	if n == 0 {
		return ErrNoTokens
	}
	start := int(p.next.Add(1))
	limited := false
	for k := 0; k < n; k++ {
		i := (start + k) % n
		if !p.available(i) {
			continue
		}
		err := fn(p.clients[i])
		switch {
		case gh.Status(err) == http.StatusUnauthorized:
			p.reject(i)
		case gh.IsRateLimited(err):
			p.rest(i)
			limited = true
		default:
			if err == nil {
				p.accept(i)
			}
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	if limited || p.Rejected() < n {
		return ErrRateLimited
	}
	return ErrTokenRejected
}
