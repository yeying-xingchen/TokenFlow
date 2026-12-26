package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

func TestSlotReleaseHintsAreIsolatedAndBounded(t *testing.T) {
	s := NewConcurrencyService(nil)
	a, stopA := s.WatchSlotReleases("user", 7)
	b, stopB := s.WatchSlotReleases("user", 7)
	x, stopX := s.WatchSlotReleases("account", 7)
	s.signalSlotRelease("user", 8)
	s.signalSlotRelease("user", 7)
	require.Empty(t, x)
	<-a
	require.Empty(t, b, "one release cannot fan out to all waiters")
	stopA()
	stopA()
	for range 100 {
		s.signalSlotRelease("user", 7)
	}
	require.Len(t, b, 1)
	stopB()
	stopX()
	require.Empty(t, s.slotWaiters)
}

func TestGatewayPolicyColdLoadExpiryAndInvalidation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var cache gatewayPolicyCache[int]
		var calls atomic.Int32
		load := func(ctx context.Context) (*int, error) {
			n := int(calls.Add(1))
			time.Sleep(10 * time.Millisecond)
			return &n, nil
		}
		ctx := context.Background()
		results := make(chan int, 20)
		for range cap(results) {
			go func() {
				value, err := cache.get(ctx, load)
				if err != nil {
					results <- -1
					return
				}
				results <- *value
			}()
		}
		for range cap(results) {
			require.Equal(t, 1, <-results)
		}
		require.EqualValues(t, 1, calls.Load())
		start := time.Now()
		for range 100 {
			_, err := cache.get(ctx, load)
			require.NoError(t, err)
		}
		require.Zero(t, time.Since(start))
		time.Sleep(time.Second)
		v, err := cache.get(ctx, load)
		require.NoError(t, err)
		require.Equal(t, 2, *v)
		cache.invalidate()
		_, err = cache.get(ctx, func(context.Context) (*int, error) { return nil, errors.New("db") })
		require.Error(t, err)
		v, err = cache.get(ctx, load)
		require.NoError(t, err)
		require.Equal(t, 3, *v)
	})
}

func TestGatewayPolicyInvalidationFencesInFlightLoad(t *testing.T) {
	var cache gatewayPolicyCache[string]
	started, finish, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	ctx := context.Background()
	go func() {
		defer close(done)
		_, _ = cache.get(ctx, func(context.Context) (*string, error) {
			close(started)
			<-finish
			v := "old"
			return &v, nil
		})
	}()
	<-started
	cache.invalidate()
	close(finish)
	<-done
	v, err := cache.get(ctx, func(context.Context) (*string, error) { v := "new"; return &v, nil })
	require.NoError(t, err)
	require.Equal(t, "new", *v)
}

func TestGatewayPolicySaveTakesEffectImmediately(t *testing.T) {
	ctx := context.Background()
	s := newOpenAIGatewayServiceWithSettings(t, nil)
	a := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
	check := func() string {
		action, _ := s.evaluateOpenAIFastPolicy(ctx, a, "gpt-5.5", OpenAIFastTierPriority)
		return action
	}
	require.Equal(t, BetaPolicyActionPass, check())
	require.NoError(t, s.settingService.SetOpenAIFastPolicySettings(ctx, openAIFastFilterPriorityPolicy()))
	require.Equal(t, BetaPolicyActionFilter, check())
	require.NoError(t, s.settingService.SetOpenAIFastPolicySettings(ctx, DefaultOpenAIFastPolicySettings()))
	require.Equal(t, BetaPolicyActionPass, check())
	claude := &Account{Platform: PlatformAnthropic, Type: AccountTypeAPIKey}
	checkBeta := func() *BetaBlockedError {
		return evaluateAnthropicBetaPolicy(ctx, s.settingService, "test-beta", claude, "claude").blockErr
	}
	require.Nil(t, checkBeta())
	require.NoError(t, s.settingService.SetBetaPolicySettings(ctx, &BetaPolicySettings{Rules: []BetaPolicyRule{{
		BetaToken: "test-beta", Scope: BetaPolicyScopeAll, Action: BetaPolicyActionBlock,
	}}}))
	require.NotNil(t, checkBeta())
}
