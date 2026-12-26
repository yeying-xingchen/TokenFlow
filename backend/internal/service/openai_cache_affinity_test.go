package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/apicompat"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestOpenAIWeightedStickyCapacitySpillover(t *testing.T) {
	for _, tc := range []struct {
		name        string
		busy, stale bool
		queued      bool
	}{
		{name: "stale_full_snapshot", stale: true},
		{name: "busy_after_snapshot", busy: true},
		{name: "busy_then_available", busy: true, stale: true},
		{name: "existing_waiters", stale: true, queued: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
			gid := int64(31)
			accounts := []Account{
				{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{gid}},
				{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{gid}},
			}
			cfg := &config.Config{}
			cfg.Gateway.OpenAIWS.LBTopK = 2
			cfg.Gateway.OpenAIWS.SchedulerScoreWeights.SessionSticky = 3
			cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:chat": 1}}
			available := map[int64]bool{1: !tc.busy, 2: true}
			load := &AccountLoadInfo{AccountID: 1}
			if tc.stale {
				load.LoadRate, load.CurrentConcurrency = 100, 1
			}
			if tc.queued {
				load.WaitingCount = 1
			}
			svc := &OpenAIGatewayService{cfg: cfg, cache: cache, accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts},
				rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService("true", "true"),
				concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{acquireResults: available, loadMap: map[int64]*AccountLoadInfo{1: load}})}
			svc.concurrencyService.SetAccountLoadBatchCacheTTL(0)
			turn := func(excluded map[int64]struct{}) *AccountSelectionResult {
				sel, _, err := svc.SelectAccountWithScheduler(context.Background(), &gid, "", "chat", "gpt-5.5", excluded, OpenAIUpstreamTransportAny, false)
				require.NoError(t, err)
				require.True(t, sel.Acquired)
				sel.ReleaseFunc()
				return sel
			}
			first := turn(nil)
			if tc.busy || tc.queued {
				require.EqualValues(t, 2, first.Account.ID)
				require.True(t, first.PreserveStickyBinding())
			} else {
				require.EqualValues(t, 1, first.Account.ID)
			}
			require.EqualValues(t, 1, cache.sessionBindings["openai:chat"])
			available[1] = true
			load.WaitingCount = 0
			for range 5 {
				require.EqualValues(t, 1, turn(nil).Account.ID)
			}
			// A real failover must still replace the binding.
			require.EqualValues(t, 2, turn(map[int64]struct{}{1: {}}).Account.ID)
			require.EqualValues(t, 2, cache.sessionBindings["openai:chat"])
		})
	}
}

// Model an agent sending a follow-up just after a generation finishes. The
// cached batch still shows that account as occupied, but Redis has freed it.
func TestWeightedStickyTwentyTurnReplay(t *testing.T) {
	t.Cleanup(resetOpenAIAdvancedSchedulerSettingCacheForTest)
	gid := int64(31)
	accounts := []Account{
		{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{gid}},
		{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{gid}},
	}
	cfg := &config.Config{}
	cfg.Gateway.OpenAIWS.LBTopK = 2
	cfg.Gateway.OpenAIWS.SchedulerScoreWeights.SessionSticky = 3
	loads := map[int64]*AccountLoadInfo{1: {AccountID: 1}, 2: {AccountID: 2}}
	svc := &OpenAIGatewayService{
		cfg: cfg, cache: &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:replay": 1}},
		accountRepo:        schedulerTestOpenAIAccountRepo{accounts: accounts},
		rateLimitService:   newOpenAIAdvancedSchedulerRateLimitService("true", "true"),
		concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{loadMap: loads}),
	}
	svc.concurrencyService.SetAccountLoadBatchCacheTTL(0)
	last := int64(1)
	switches, hits := 0, 0
	for turn := range 20 {
		for id, load := range loads {
			load.CurrentConcurrency, load.LoadRate = 0, 0
			if id == int64(1+turn%2) {
				load.CurrentConcurrency, load.LoadRate = 1, 100
			}
		}
		sel, decision, err := svc.SelectAccountWithScheduler(context.Background(), &gid, "", "replay", "gpt-5.5", nil, OpenAIUpstreamTransportAny, false)
		require.NoError(t, err)
		require.True(t, sel.Acquired)
		sel.ReleaseFunc()
		if sel.Account.ID != last {
			switches++
		}
		if decision.StickySessionHit {
			hits++
		}
		last = sel.Account.ID
	}
	t.Logf("20 turns, %d sticky hits, %d account switches", hits, switches)
	require.Zero(t, switches)
	require.Equal(t, 20, hits)
}

func TestOpenAILegacyBPSPreferenceOnlyForColdSessions(t *testing.T) {
	gid := int64(10)
	accounts := []Account{
		{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, GroupIDs: []int64{gid}},
		{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true, GroupIDs: []int64{gid}, Extra: map[string]any{"openai_excel_bps": true}},
	}
	cache := &schedulerTestGatewayCache{sessionBindings: map[string]int64{"openai:warm": 1}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, accountRepo: schedulerTestOpenAIAccountRepo{accounts: accounts}, cache: cache}
	for _, tc := range []struct {
		session string
		want    int64
	}{{"warm", 1}, {"cold", 2}, {"warm", 1}} {
		a, err := svc.SelectAccountForModel(context.Background(), &gid, tc.session, "gpt-6-astra")
		require.NoError(t, err)
		require.Equal(t, tc.want, a.ID)
	}
}

func TestOpenAIMessagesMetadataRoutingSurvivesCompaction(t *testing.T) {
	makeHash := func(keyID int64, session, text string) string {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
		c.Set("api_key", &APIKey{ID: keyID})
		userID := FormatMetadataUserID("device", "account", session, "2.1.80")
		body, err := json.Marshal(gin.H{"metadata": gin.H{"user_id": userID}, "model": "gpt-5.5", "messages": []gin.H{{"role": "user", "content": text}}})
		require.NoError(t, err)
		return (&OpenAIGatewayService{}).GenerateSessionHash(c, body)
	}
	first := makeHash(1, "thread-A", "question")
	require.Equal(t, first, makeHash(1, "thread-A", "summary"))
	require.NotEqual(t, first, makeHash(1, "thread-B", "question"))
	require.NotEqual(t, first, makeHash(2, "thread-A", "question"))
}

func TestRequestSessionHashReplacesLegacyFallback(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/messages", nil)
	svc := &OpenAIGatewayService{}
	svc.GenerateSessionHash(c, []byte(`{"model":"gpt-5.5","messages":[{"role":"user","content":"hi"}]}`))
	current, legacy := deriveOpenAISessionHashes("explicit-session")
	require.Equal(t, current, DeriveRequestSessionHash(c, "explicit-session"))
	require.Equal(t, legacy, openAILegacySessionHashFromContext(c.Request.Context()))
}

type affinityTTLCache struct {
	schedulerTestGatewayCache
	bound, refreshed time.Duration
}

func (c *affinityTTLCache) SetSessionAccountID(ctx context.Context, groupID int64, hash string, id int64, ttl time.Duration) error {
	c.bound = ttl
	return c.schedulerTestGatewayCache.SetSessionAccountID(ctx, groupID, hash, id, ttl)
}

func (c *affinityTTLCache) RefreshSessionTTL(_ context.Context, _ int64, _ string, ttl time.Duration) error {
	c.refreshed = ttl
	return nil
}

func TestOpenAILegacyStickyRespectsConfiguredTTL(t *testing.T) {
	for _, batch := range []bool{true, false} {
		gid := int64(9)
		cfg := &config.Config{}
		cfg.Gateway.Scheduling.LoadBatchEnabled = batch
		cfg.Gateway.OpenAIWS.StickySessionTTLSeconds = 7200
		cache := &affinityTTLCache{}
		svc := &OpenAIGatewayService{cfg: cfg, cache: cache, concurrencyService: NewConcurrencyService(schedulerTestConcurrencyCache{}),
			accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Concurrency: 1, GroupIDs: []int64{gid}}}}}
		for range 2 {
			sel, err := svc.SelectAccountWithLoadAwareness(context.Background(), &gid, "ttl", "gpt-5.5", nil)
			require.NoError(t, err)
			sel.ReleaseFunc()
		}
		require.Equal(t, 2*time.Hour, cache.bound)
		require.Equal(t, cache.bound, cache.refreshed)
	}
}

func TestOpenAIChatCacheKeyUsesOnlyLeadingInstructions(t *testing.T) {
	req := &apicompat.ChatCompletionsRequest{Model: "gpt-5.5", Messages: []apicompat.ChatMessage{
		{Role: "developer", Content: []byte(`"first"`)}, {Role: "user", Content: []byte(`"question"`)},
	}}
	key := deriveCompatPromptCacheKey(req, req.Model)
	req.Messages = append(req.Messages, apicompat.ChatMessage{Role: "assistant", Content: []byte(`"answer"`)},
		apicompat.ChatMessage{Role: "system", Content: []byte(`"turn reminder"`)}, apicompat.ChatMessage{Role: "user", Content: []byte(`"continue"`)})
	require.Equal(t, key, deriveCompatPromptCacheKey(req, req.Model))
	req.Messages[0].Content = []byte(`"other project"`)
	require.NotEqual(t, key, deriveCompatPromptCacheKey(req, req.Model))
}

func TestOpenAIResponsesThreadCacheAffinity(t *testing.T) {
	ctx := func(keyID int64, thread string) *gin.Context {
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.Header.Set("thread-id", thread)
		c.Set("api_key", &APIKey{ID: keyID})
		SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
		return c
	}
	first := []byte(`{"model":"gpt-5.5","instructions":"be concise","stream":true,"input":"hello"}`)
	next := []byte(`{"model":"gpt-5.5","instructions":"be concise","stream":true,"input":"compacted summary","client_metadata":{"thread_id":"task-1"}}`)
	svc := &OpenAIGatewayService{cfg: &config.Config{}, toolCorrector: NewCodexToolCorrector()}
	hash := svc.GenerateSessionHash(ctx(7, "task-1"), first)
	require.NotEmpty(t, hash)
	require.Equal(t, hash, svc.GenerateSessionHash(ctx(7, ""), next))
	require.NotEqual(t, hash, svc.GenerateSessionHash(ctx(7, "task-2"), first))
	require.NotEqual(t, hash, svc.GenerateSessionHash(ctx(8, "task-1"), first))
	meta := ctx(7, "")
	meta.Request.Header.Set(openAIWSTurnMetadataHeader, `{"thread_id":"task-1","request_kind":"prewarm"}`)
	require.Equal(t, hash, svc.GenerateSessionHash(meta, first))
	meta.Request.Header.Set(openAIWSTurnMetadataHeader, `{"thread_id":"task-1","request_kind":"memory"}`)
	require.NotEqual(t, hash, svc.GenerateSessionHash(meta, first))
	meta.Request.Header.Set("session-id", "primary")
	require.Equal(t, DeriveSessionHashFromSeed("primary"), svc.GenerateSessionHash(meta, next))
	require.Equal(t, DeriveSessionHashFromSeed("client"), svc.GenerateSessionHash(ctx(7, "task-1"), []byte(`{"prompt_cache_key":"client"}`)))
	forward := func(c *gin.Context, body []byte, account *Account) (string, string) {
		up := &httpUpstreamRecorder{resp: &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/event-stream"}}, Body: io.NopCloser(strings.NewReader("data: [DONE]\n\n"))}}
		svc.httpUpstream = up
		_, err := svc.Forward(c.Request.Context(), c, account, body)
		require.NoError(t, err)
		return gjson.GetBytes(up.lastBody, "prompt_cache_key").String(), up.lastReq.Header.Get("session_id")
	}
	api := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test"}, Extra: map[string]any{"openai_responses_supported": true}}
	oauth := newTestOAuthAccount(2, nil)
	oauth.Credentials = map[string]any{"access_token": "test", "chatgpt_account_id": "test-account"}
	for _, account := range []*Account{api, oauth} {
		a, _ := forward(ctx(7, "task-1"), first, account)
		b, _ := forward(ctx(7, ""), next, account)
		other, _ := forward(ctx(8, "task-1"), first, account)
		require.NotEmpty(t, a)
		require.Equal(t, a, b)
		require.NotEqual(t, a, other)
		require.NotContains(t, a, "task-1")
	}
	for _, val := range []string{`null`, `""`, `"chosen"`} {
		raw := []byte(strings.Replace(string(first), `"input":`, `"prompt_cache_key":`+val+`,"input":`, 1))
		key, _ := forward(ctx(7, "task-1"), raw, api)
		require.Equal(t, gjson.Parse(val).String(), key)
	}
	api.Credentials["base_url"] = "https://relay.example/v1"
	key, _ := forward(ctx(7, "task-1"), first, api)
	require.Empty(t, key, "do not extend third-party wire schemas")
	oauth.Extra = map[string]any{"openai_passthrough": true}
	pass := func(id int64, header string) string {
		c := ctx(id, "")
		c.Request.Header.Set(header, "same-session")
		key, session := forward(c, first, oauth)
		require.Empty(t, key, "passthrough must not gain a body key")
		return session
	}
	alias := pass(7, "X-Session-Affinity")
	require.NotEmpty(t, alias)
	require.Equal(t, pass(7, "session_id"), alias)
	require.NotEqual(t, pass(8, "X-Session-Affinity"), alias)
	require.Empty(t, pass(7, "X-Request-ID"))
}
