package service

import (
	"context"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
)

// Only the gateway shares these read-only rule snapshots. Admin reads stay
// uncached; the user, model and account decision is evaluated on every call.
// Local writes invalidate immediately. Bound cross-replica staleness to 1s.
type gatewayPolicyCache[T any] struct {
	entry atomic.Pointer[gatewayPolicyEntry[T]]
	group singleflight.Group
}

type gatewayPolicyEntry[T any] struct {
	rules *T
	until time.Time
}

func (c *gatewayPolicyCache[T]) invalidate() {
	// A new pointer also invalidates a cold load that started with nil.
	c.entry.Store(&gatewayPolicyEntry[T]{})
	c.group.Forget("load")
}

func (c *gatewayPolicyCache[T]) get(ctx context.Context, load func(context.Context) (*T, error)) (*T, error) {
	if hit := c.entry.Load(); hit != nil && time.Now().Before(hit.until) {
		return hit.rules, nil
	}
	done := c.group.DoChan("load", func() (any, error) {
		prev := c.entry.Load()
		now := time.Now()
		if prev != nil && now.Before(prev.until) {
			return prev.rules, nil
		}
		// One disconnected request must not cancel everyone else's lookup.
		dbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), gatewayForwardingDBTimeout)
		defer cancel()
		rules, err := load(dbCtx)
		if err == nil && rules != nil {
			c.entry.CompareAndSwap(prev, &gatewayPolicyEntry[T]{rules: rules, until: now.Add(time.Second)})
		}
		return rules, err
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case result := <-done:
		rules, _ := result.Val.(*T)
		return rules, result.Err
	}
}
