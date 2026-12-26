package repository

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func newTestConcurrencyCache(t *testing.T) (*concurrencyCache, int64) {
	t.Helper()
	mr := miniredis.RunT(t)
	now := int64(1700000000)
	mr.SetTime(time.Unix(now, 0))
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })
	return NewConcurrencyCache(rdb, 5, 30).(*concurrencyCache), now
}

func TestConcurrencyCacheAcquireConcurrentLimitAndRetry(t *testing.T) {
	cache, now := newTestConcurrencyCache(t)
	ctx := context.Background()
	key := accountSlotKey(1)
	require.NoError(t, cache.rdb.ZAdd(ctx, liveAccountSlotKey(1), redis.Z{Member: "live", Score: float64(now)}).Err())
	const workers = 12
	type result struct {
		ok  bool
		err error
	}
	results := make(chan result, workers)
	for i := range workers {
		go func() {
			ok, err := cache.AcquireAccountSlot(ctx, 1, 4, strconv.Itoa(i))
			results <- result{ok, err}
		}()
	}
	acquired := 0
	for range workers {
		r := <-results
		require.NoError(t, r.err)
		if r.ok {
			acquired++
		}
	}
	require.Equal(t, 3, acquired)
	members, err := cache.rdb.ZRange(ctx, key, 0, -1).Result()
	require.NoError(t, err)
	require.Len(t, members, 3)
	require.NoError(t, cache.rdb.ZAdd(ctx, key, redis.Z{Member: members[0], Score: float64(now - 1)}).Err())
	ok, err := cache.AcquireAccountSlot(ctx, 1, 4, members[0])
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, float64(now), cache.rdb.ZScore(ctx, key, members[0]).Val())
	require.Equal(t, int64(3), cache.rdb.ZCard(ctx, key).Val())
}

type slotRoundTripHook struct {
	calls [][]string
	fail  error
}

func (h *slotRoundTripHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h *slotRoundTripHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		h.calls = append(h.calls, []string{cmd.Name()})
		return next(ctx, cmd)
	}
}
func (h *slotRoundTripHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return func(ctx context.Context, cmds []redis.Cmder) error {
		if h.fail != nil {
			return h.fail
		}
		names := make([]string, len(cmds))
		for i, cmd := range cmds {
			names[i] = cmd.Name()
		}
		h.calls = append(h.calls, names)
		return next(ctx, cmds)
	}
}

func TestConcurrencyAdmissionRoundTrips(t *testing.T) {
	cache, now := newTestConcurrencyCache(t)
	ctx := context.Background()
	hook := &slotRoundTripHook{}
	cache.rdb.AddHook(hook)
	for _, tc := range []struct {
		name, index string
		ttl         int
		admit       func(int64) (bool, error)
	}{
		{"account", accountActiveIndexKey, 300, func(id int64) (bool, error) { return cache.AcquireAccountSlot(ctx, id, 1, "held") }},
		{"user", userActiveIndexKey, 300, func(id int64) (bool, error) { return cache.AcquireUserSlot(ctx, id, 1, "held") }},
		{"account_queue", accountActiveIndexKey, 30, func(id int64) (bool, error) { return cache.IncrementAccountWaitCount(ctx, id, 1) }},
		{"user_queue", userActiveIndexKey, 30, func(id int64) (bool, error) { return cache.IncrementWaitCount(ctx, id, 1) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := tc.admit(100)
			require.NoError(t, err)
			require.True(t, ok)
			hook.calls = nil
			ok, err = tc.admit(200)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, [][]string{{"evalsha"}}, hook.calls)
			require.Equal(t, float64(now+int64(tc.ttl)), cache.rdb.ZScore(ctx, tc.index, "200").Val())
		})
	}
}

type slotCrossSlotError struct{}

func (slotCrossSlotError) Error() string {
	return "CROSSSLOT Keys in request don't hash to the same slot"
}
func (slotCrossSlotError) RedisError() {}

type rejectCombinedAdmissionHook struct {
	slotRoundTripHook
	rejections int
}

func (h *rejectCombinedAdmissionHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() == "evalsha" || cmd.Name() == "eval" {
			for _, arg := range cmd.Args() {
				if arg == userActiveIndexKey {
					h.rejections++
					cmd.SetErr(slotCrossSlotError{})
					return cmd.Err()
				}
			}
		}
		return next(ctx, cmd)
	}
}

func TestConcurrencyAdmissionIndexFallback(t *testing.T) {
	ctx := context.Background()
	t.Run("cluster", func(t *testing.T) {
		cache, now := newTestConcurrencyCache(t)
		hook := &rejectCombinedAdmissionHook{}
		cache.rdb.AddHook(hook)
		for i := 1; i <= 2; i++ {
			ok, err := cache.IncrementWaitCount(ctx, 7, 2)
			require.NoError(t, err)
			require.True(t, ok)
			require.Equal(t, strconv.Itoa(i), cache.rdb.Get(ctx, waitQueueKey(7)).Val())
			require.Equal(t, float64(now+30), cache.rdb.ZScore(ctx, userActiveIndexKey, "7").Val())
		}
		require.Equal(t, 1, hook.rejections, "remember split mode after CROSSSLOT")
	})
	t.Run("damaged_secondary_index", func(t *testing.T) {
		cache, _ := newTestConcurrencyCache(t)
		require.NoError(t, cache.rdb.Set(ctx, accountActiveIndexKey, "wrong-type", 0).Err())
		ok, err := cache.IncrementAccountWaitCount(ctx, 7, 2)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, "1", cache.rdb.Get(ctx, accountWaitKey(7)).Val())
		ok, err = cache.AcquireAccountSlot(ctx, 7, 1, "first")
		require.NoError(t, err)
		require.True(t, ok)
		ok, err = cache.AcquireAccountSlot(ctx, 7, 1, "second")
		require.NoError(t, err)
		require.False(t, ok)
	})
}

func TestConcurrencyCacheReleaseRoundTrips(t *testing.T) {
	cache, _ := newTestConcurrencyCache(t)
	ctx := context.Background()
	ok, err := cache.AcquireAccountSlot(ctx, 1, 1, "done")
	require.NoError(t, err)
	require.True(t, ok)
	hook := &slotRoundTripHook{fail: errors.New("pipeline rejected")}
	cache.rdb.AddHook(hook)
	require.ErrorIs(t, cache.ReleaseAccountSlot(ctx, 1, "done"), hook.fail)
	hook.fail = nil
	require.NoError(t, cache.ReleaseAccountSlot(ctx, 1, "done"))
	require.Equal(t, [][]string{{"zrem", "eval", "get"}, {"zrem"}}, hook.calls)
}

func TestConcurrencyCacheReleaseRefreshesIndex(t *testing.T) {
	cache, now := newTestConcurrencyCache(t)
	ctx := context.Background()
	rdb := cache.rdb
	for _, spec := range []slotIndexSpec{accountSlotIndex, userSlotIndex} {
		t.Run(spec.indexKey, func(t *testing.T) {
			release := cache.ReleaseAccountSlot
			if spec.indexKey == userActiveIndexKey {
				release = cache.ReleaseUserSlot
			}
			key := spec.slotKey(123)
			require.NoError(t, rdb.ZAdd(ctx, key,
				redis.Z{Member: "expired", Score: float64(now - 300)},
				redis.Z{Member: "active", Score: float64(now - 299)},
				redis.Z{Member: "done", Score: float64(now)},
			).Err())
			require.NoError(t, rdb.Set(ctx, spec.waitKey(123), 1, 0).Err())
			require.NoError(t, release(ctx, 123, "done"))
			require.Equal(t, []string{"active"}, rdb.ZRange(ctx, key, 0, -1).Val())
			require.Equal(t, float64(now+300), rdb.ZScore(ctx, spec.indexKey, "123").Val())
			require.NoError(t, release(ctx, 123, "active"))
			require.Equal(t, float64(now+30), rdb.ZScore(ctx, spec.indexKey, "123").Val())
			require.NoError(t, rdb.Del(ctx, spec.waitKey(123)).Err())
			require.NoError(t, release(ctx, 123, "active"))
			require.ErrorIs(t, rdb.ZScore(ctx, spec.indexKey, "123").Err(), redis.Nil)
		})
	}
}

func TestConcurrencyCacheReleaseErrors(t *testing.T) {
	cache, now := newTestConcurrencyCache(t)
	ctx := context.Background()
	rdb := cache.rdb
	require.NoError(t, rdb.Set(ctx, accountSlotKey(1), "wrong-type", 0).Err())
	require.ErrorContains(t, cache.ReleaseAccountSlot(ctx, 1, "done"), "WRONGTYPE")

	// A broken wait counter or index must not mask a successful release.
	for _, key := range []string{accountWaitKey(2), accountActiveIndexKey} {
		require.NoError(t, rdb.ZAdd(ctx, accountSlotKey(2), redis.Z{Member: "done", Score: float64(now)}).Err())
		if key == accountWaitKey(2) {
			require.NoError(t, rdb.LPush(ctx, key, "wrong-type").Err())
		} else {
			require.NoError(t, rdb.Set(ctx, key, "wrong-type", 0).Err())
		}
		require.NoError(t, cache.ReleaseAccountSlot(ctx, 2, "done"))
		require.ErrorIs(t, rdb.ZScore(ctx, accountSlotKey(2), "done").Err(), redis.Nil)
		require.NoError(t, rdb.Del(ctx, key).Err())
	}
}

func TestConcurrencyCacheBatchExpiryAndLoad(t *testing.T) {
	cache, now := newTestConcurrencyCache(t)
	ctx := context.Background()
	rdb := cache.rdb
	for _, key := range []string{accountSlotKey(1), userSlotKey(1), apiKeySlotKey(1)} {
		require.NoError(t, rdb.ZAdd(ctx, key,
			redis.Z{Member: "expired", Score: float64(now - 300)},
			redis.Z{Member: "active", Score: float64(now - 299)},
		).Err())
	}
	for _, key := range []string{liveAccountSlotKey(1), liveUserSlotKey(1), liveAPIKeySlotKey(1)} {
		require.NoError(t, rdb.ZAdd(ctx, key,
			redis.Z{Member: "expired", Score: float64(now - 60)},
			redis.Z{Member: "active", Score: float64(now - 59)},
		).Err())
	}
	require.NoError(t, rdb.Set(ctx, accountWaitKey(1), 2, 0).Err())
	require.NoError(t, rdb.Set(ctx, waitQueueKey(1), 1, 0).Err())
	accounts, err := cache.GetAccountsLoadBatch(ctx, []service.AccountWithConcurrency{
		{ID: 2}, {ID: 1, MaxConcurrency: 4}, {ID: 1, MaxConcurrency: 3},
	})
	require.NoError(t, err)
	require.Equal(t, &service.AccountLoadInfo{AccountID: 1, CurrentConcurrency: 2, WaitingCount: 2, LoadRate: 133}, accounts[1])
	require.Equal(t, &service.AccountLoadInfo{AccountID: 2}, accounts[2])
	users, err := cache.GetUsersLoadBatch(ctx, []service.UserWithConcurrency{{ID: 1}})
	require.NoError(t, err)
	require.Equal(t, &service.UserLoadInfo{UserID: 1, CurrentConcurrency: 2, WaitingCount: 1}, users[1])
	for _, batch := range []func(context.Context, []int64) (map[int64]int, error){cache.GetAccountConcurrencyBatch, cache.GetAPIKeyConcurrencyBatch} {
		counts, err := batch(ctx, []int64{1, 2})
		require.NoError(t, err)
		require.Equal(t, map[int64]int{1: 2, 2: 0}, counts)
	}
	for _, key := range []string{accountSlotKey(1), userSlotKey(1), apiKeySlotKey(1), liveAccountSlotKey(1), liveUserSlotKey(1), liveAPIKeySlotKey(1)} {
		require.Equal(t, []string{"active"}, rdb.ZRange(ctx, key, 0, -1).Val(), key)
	}
}
