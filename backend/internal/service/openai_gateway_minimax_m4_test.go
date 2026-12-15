package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestMiniMaxM4ResponsesStreamRejectedBeforeUpstream(t *testing.T) {
	const body = `{"model":"MiniMax-M4","input":"hello","stream":true,"reasoning":{"effort":"max"}}`
	upstream := &httpUpstreamRecorder{err: errors.New("must not reach upstream")}
	svc := &OpenAIGatewayService{httpUpstream: upstream}
	account := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Credentials: map[string]any{"api_key": "test-key"}}
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	result, err := svc.Forward(context.Background(), c, account, []byte(body))
	require.Error(t, err)
	require.Nil(t, result)
	require.Empty(t, upstream.requests)
	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "model_not_found", gjson.GetBytes(rec.Body.Bytes(), "error.type").String())
}

func TestOpenCodeResponsesStreamRecordsMaxAndBillsTokens(t *testing.T) {
	const body = `{"model":"gpt-5.6","input":"hello","stream":true,"reasoning":{"effort":"max"}}`
	const completed = `{"type":"response.completed","response":{"id":"resp_gpt","model":"gpt-5.6","status":"completed","output":[],"usage":{"input_tokens":1200,"input_tokens_details":{"cached_tokens":800},"output_tokens":300}}}`
	upstream := &httpUpstreamRecorder{resp: &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader("data: " + completed + "\n\n")),
	}}
	usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
	billingRepo := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
	svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(usageRepo, billingRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil)
	svc.cfg.Default.RateMultiplier = 1
	svc.httpUpstream = upstream
	// 固定价卡，独立验证缓存扣减和流式推理用量，不依赖生产定价。
	svc.billingService = &BillingService{fallbackPrices: map[string]*ModelPricing{
		"gpt-5.6": {InputPricePerToken: 8e-7, OutputPricePerToken: 3.1e-6, CacheReadPricePerToken: 5e-8},
	}}
	svc.resolver = NewModelPricingResolver(nil, svc.billingService)
	account := &Account{
		ID:       1,
		Platform: PlatformOpenCodeGo,
		Type:     AccountTypeAPIKey,
		Credentials: map[string]any{
			"account_mode": AccountModeZen,
			"api_protocol": APIProtocolResponses,
			"api_key":      "test-key",
		},
	}

	ctx := context.Background()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(body))
	SetOpenAIClientTransport(c, OpenAIClientTransportHTTP)
	result, err := svc.Forward(ctx, c, account, []byte(body))
	require.NoError(t, err)
	require.Equal(t, "/zen/v1/responses", upstream.lastReq.URL.Path)
	require.Equal(t, "max", gjson.GetBytes(upstream.lastBody, "reasoning.effort").String())

	err = svc.RecordUsage(ctx, &OpenAIRecordUsageInput{
		Result:  result,
		Account: account,
		User:    &User{ID: 21},
		APIKey:  &APIKey{ID: 22, Group: &Group{Platform: PlatformOpenCodeGo, RateMultiplier: 1}},
	})
	require.NoError(t, err)
	log := usageRepo.lastLog
	require.NotNil(t, log)
	require.NotNil(t, billingRepo.lastCmd)
	require.NotNil(t, log.ReasoningEffort)
	assert.Equal(t, "max", *log.ReasoningEffort)
	assert.Equal(t, 400, log.InputTokens)
	assert.Equal(t, 300, log.OutputTokens)
	assert.Equal(t, 800, log.CacheReadTokens)
	assert.InDelta(t, 0.00032, log.InputCost, 1e-12)
	assert.InDelta(t, 0.00093, log.OutputCost, 1e-12)
	assert.InDelta(t, 0.00004, log.CacheReadCost, 1e-12)
	assert.InDelta(t, 0.00129, log.ActualCost, 1e-12)
	assert.InDelta(t, 0.00129, billingRepo.lastCmd.BalanceCost, 1e-12)
}
