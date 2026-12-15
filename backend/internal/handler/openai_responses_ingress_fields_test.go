package handler

import (
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestResponsesIngressToolScanMatchesSeparateGates(t *testing.T) {
	const history = `{"type":"function_call","call_id":"c"},{"type":"function_call_output","call_id":"c","output":"ok"}`
	const agent = `{"type":"function_call_\u006futput","namespace":"ag\u0065nt","name":"terminal_info","output":"ctx"}`
	const automation = `{"type":"function_call_output","namespace":"codex_app","name":"automation_update","output":"<heartbeat><automation_id>wiki</automation_id></heartbeat>"}`
	const delegation = `{"type":"function_call_output","namespace":"codex_tui","name":"create_thread","output":"` + delegationEnvelope + `"}`
	h := &OpenAIGatewayHandler{}
	log := zap.NewNop()
	for name, raw := range map[string]string{
		"history then injected outputs": `{"input":[` + history + `,` + agent + `,` + automation + `,` + delegation + `]}`,
		"only rewritten output":         `  {"\u0069nput":[` + agent + `]}`,
		"orphan after rewrite":          `{"input":[` + agent + `,{"type":"function_call_output","call_id":"x"}]}`,
		"prior response":                `{"input":[{"type":"function_call_output"}],"previous_response_id":" resp_1 "}`,
		"escaped orphan":                `{"input":[{"\u0074ype":"function_call_\u006futput"}]}`,
		"tool search alone":             `{"input":[{"type":"tool_search_output"}]}`,
		"mixed references":              `{"input":[{"type":"item_reference","id":"x"},{"type":"function_call_output","call_id":"x"},{"type":"tool_search_output","call_id":"y"}]}`,
		"duplicate input":               `{"input":[{"type":"tool_search_output"}],"input":[{"type":"function_call_output"}]}`,
		"duplicate name":                `{"input":[{"type":"function_call_output","namespace":"agent","name":"a","name":"b","output":"test"}]}`,
		"literal in content":            `{"input":[{"type":"message","content":"function_call_output"}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			body := []byte(raw)
			want, _ := normalizeCodexUntrustedContext(body)
			want, _ = normalizeCodexAutomationBootstrap(want)
			want, _ = normalizeCodexDelegationBootstrap(want)
			fields := parseOpenAIResponsesIngressFields(body)
			got := normalizeCodexIngressOutputs(body, &fields, log)
			require.Equal(t, want, got)
			oldRec, newRec := httptest.NewRecorder(), httptest.NewRecorder()
			oldCtx, _ := gin.CreateTestContext(oldRec)
			newCtx, _ := gin.CreateTestContext(newRec)
			require.Equal(t, h.validateFunctionCallOutputRequest(oldCtx, want, log), h.validateIngressToolOutputs(newCtx, got, &fields, log))
			require.Equal(t, oldRec.Code, newRec.Code)
			require.Equal(t, oldRec.Body.String(), newRec.Body.String())
		})
	}
}

func TestParseOpenAIResponsesIngressFields(t *testing.T) {
	body := []byte(`{
		"model": "gpt-6.2-astra",
		"stream": true,
		"service_tier": "fast",
		"previous_response_id": " resp_abc ",
		"reasoning": {"effort": " medium "},
		"reasoning_effort": " high ",
		"output_config": {"effort": " low "}
	}`)
	fields := parseOpenAIResponsesIngressFields(body)
	require.True(t, fields.ModelValid)
	require.Equal(t, "gpt-6.2-astra", fields.Model)
	require.True(t, fields.StreamValid)
	require.True(t, fields.Stream)
	require.Equal(t, "resp_abc", fields.PreviousResponseID)
	require.Equal(t, "medium", fields.ReasoningEffort)
	require.Equal(t, "high", fields.ReasoningEffortTop)
	require.Equal(t, "low", fields.OutputConfigEffort)

	tier, err := service.ValidateOpenAIServiceTierResult(fields.ServiceTier)
	require.NoError(t, err)
	require.Equal(t, "priority", tier)

	// Invalid stream type.
	badStream := parseOpenAIResponsesIngressFields([]byte(`{"model":"gpt-6.2-astra","stream":"true"}`))
	require.True(t, badStream.ModelValid)
	require.False(t, badStream.StreamValid)

	// Missing/non-string model.
	missingModel := parseOpenAIResponsesIngressFields([]byte(`{"stream":false}`))
	require.False(t, missingModel.ModelValid)
	require.True(t, missingModel.StreamValid)
	require.False(t, missingModel.Stream)

	// Escaped keys.
	escaped := parseOpenAIResponsesIngressFields([]byte(`{"\u006dodel":"gpt-6.2-astra","\u0073tream":true,"service_tier":"invalid"}`))
	require.True(t, escaped.ModelValid)
	require.Equal(t, "gpt-6.2-astra", escaped.Model)
	require.True(t, escaped.StreamValid)
	require.True(t, escaped.Stream)
	_, err = service.ValidateOpenAIServiceTierResult(escaped.ServiceTier)
	require.Error(t, err)

	// Non-object root.
	arr := parseOpenAIResponsesIngressFields([]byte(`[{"model":"x"}]`))
	require.False(t, arr.ModelValid)
	require.True(t, arr.StreamValid)

	// Duplicate parent keys keep scanning until nested effort exists.
	dupParent := parseOpenAIResponsesIngressFields([]byte(`{"model":"gpt-6.2-astra","reasoning":{},"reasoning":{"effort":"xhigh"},"output_config":null,"output_config":{"effort":"low"}}`))
	require.Equal(t, "xhigh", dupParent.ReasoningEffort)
	require.Equal(t, "low", dupParent.OutputConfigEffort)
}

func TestRequestMaxOutputTokensSinglePassPriority(t *testing.T) {
	tests := []struct {
		name string
		body string
		want int
	}{
		{
			name: "max_tokens wins even when last",
			body: `{"generation_config":{"max_output_tokens":50},"generationConfig":{"maxOutputTokens":40},"max_output_tokens":30,"max_completion_tokens":20,"max_tokens":10}`,
			want: 10,
		},
		{
			name: "max_completion_tokens wins when max_tokens absent or non-positive",
			body: `{"max_tokens":0,"max_output_tokens":30,"max_completion_tokens":20}`,
			want: 20,
		},
		{
			name: "max_output_tokens wins over generationConfig",
			body: `{"generationConfig":{"maxOutputTokens":40},"max_output_tokens":30}`,
			want: 30,
		},
		{
			name: "generationConfig camelCase wins over snake_case",
			body: `{"generation_config":{"max_output_tokens":50},"generationConfig":{"maxOutputTokens":40}}`,
			want: 40,
		},
		{
			name: "generation_config snake_case fallback",
			body: `{"generation_config":{"max_output_tokens":50}}`,
			want: 50,
		},
		{
			name: "absent or non-object returns zero",
			body: `[{"max_tokens":10}]`,
			want: 0,
		},
		{
			name: "duplicate parent keys keep scanning for nested maxOutputTokens",
			body: `{"generationConfig":null,"generationConfig":{"maxOutputTokens":40},"generation_config":{"max_output_tokens":50}}`,
			want: 40,
		},
		{
			name: "duplicate snake_case parent keys keep scanning for nested max_output_tokens",
			body: `{"generation_config":{},"generation_config":{"max_output_tokens":55}}`,
			want: 55,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, requestMaxOutputTokens([]byte(tc.body)))
		})
	}
}
