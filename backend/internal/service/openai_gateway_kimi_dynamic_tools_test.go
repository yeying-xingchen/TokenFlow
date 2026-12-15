//go:build unit

package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestChatDynamicToolsAcrossProtocols(t *testing.T) {
	gin.SetMode(gin.TestMode)
	body := []byte(`{
		"model":"gpt-oss:120b-cloud",
		"tools":[
			{"type":"function","function":{"name":"Lookup","parameters":{"type":"object"}}},
			{"type":"function","function":{"name":"Calculator","parameters":{"type":"object","properties":{"expr":{"type":"string"}},"required":["expr"]}}}
		],
		"tool_choice":"required",
		"messages":[
			{"role":"system","content":"Answer briefly."},
			{"role":"user","content":"Calculate 23 * 47.","tools":[{"type":"function","function":{"name":"IgnoreMe"}}]}
		]
	}`)
	for _, protocol := range []string{APIProtocolChatCompletions, APIProtocolResponses, APIProtocolAnthropic} {
		t.Run(protocol, func(t *testing.T) {
			upstream := &httpUpstreamRecorder{err: errors.New("stop after capture")}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			account := adaptiveProtocolTestAccount(PlatformOllamaCloud, map[string]any{protocol: "http://relay.example"})
			account.Credentials["api_protocol"] = protocol
			c := adaptiveProtocolTestContext("/v1/chat/completions", body)
			_, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
			require.Error(t, err)
			require.NotNil(t, upstream.lastReq)
			out := gjson.ParseBytes(upstream.lastBody)
			schema := gjson.GetBytes(body, "tools.1.function.parameters").Raw
			switch protocol {
			case APIProtocolChatCompletions:
				require.JSONEq(t, string(body), string(upstream.lastBody))
			case APIProtocolResponses:
				require.JSONEq(t, `["Lookup","Calculator"]`, out.Get("tools.#.name").Raw)
				require.JSONEq(t, schema, out.Get("tools.1.parameters").Raw)
				require.Equal(t, "required", out.Get("tool_choice").String())
				require.Len(t, out.Get("input").Array(), 2)
			case APIProtocolAnthropic:
				require.JSONEq(t, `["Lookup","Calculator"]`, out.Get("tools.#.name").Raw)
				require.JSONEq(t, schema, out.Get("tools.1.input_schema").Raw)
				require.Equal(t, "any", out.Get("tool_choice.type").String())
				require.Equal(t, "Answer briefly.", out.Get("system").String())
			}
		})
	}
}

func TestRetiredKimiDynamicToolsRejectedAcrossProtocols(t *testing.T) {
	body := []byte(`{"model":"kimi-k3.1-pro","messages":[{"role":"user","content":"Calculate 23 * 47."},{"role":"system","tools":[{"type":"function","function":{"name":"Calculator","parameters":{"type":"object"}}}]}]}`)
	for _, protocol := range []string{APIProtocolChatCompletions, APIProtocolResponses, APIProtocolAnthropic} {
		t.Run(protocol, func(t *testing.T) {
			upstream := &httpUpstreamRecorder{err: errors.New("must not reach upstream")}
			svc := &OpenAIGatewayService{cfg: rawChatCompletionsTestConfig(), httpUpstream: upstream}
			account := adaptiveProtocolTestAccount(PlatformOllamaCloud, nil)
			account.Credentials["api_protocol"] = protocol
			c := adaptiveProtocolTestContext("/v1/chat/completions", body)
			result, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, "", "")
			require.Error(t, err)
			require.Nil(t, result)
			require.Equal(t, http.StatusNotFound, c.Writer.Status())
			require.Empty(t, upstream.requests)
		})
	}
}
