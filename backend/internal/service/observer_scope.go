package service

import "context"

type observerScopeContextKey struct{}

func WithObserverScope(ctx context.Context, groupIDs []int64) context.Context {
	return context.WithValue(ctx, observerScopeContextKey{}, groupIDs)
}

func ObserverScope(ctx context.Context) ([]int64, bool) {
	ids, ok := ctx.Value(observerScopeContextKey{}).([]int64)
	return ids, ok
}
