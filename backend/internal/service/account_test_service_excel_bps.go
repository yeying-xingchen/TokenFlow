package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func (s *AccountTestService) testExcelBPSAccountConnection(c *gin.Context, account *Account, modelID, prompt string) error {
	model := strings.TrimSpace(modelID)
	if model == "" {
		model = openai.DefaultTestModel
	}
	model = account.GetMappedModel(model)
	prompt = promptOrDefault(prompt)
	s.sendEvent(c, TestEvent{Type: "test_start", Model: model})
	body, err := buildExcelBPSAccountTestBody(model, prompt)
	if err != nil {
		return s.sendErrorAndEnd(c, "Failed to create Excel BPS test payload")
	}
	probe := httptest.NewRecorder()
	probeCtx, _ := gin.CreateTestContext(probe)
	probeCtx.Request = c.Request.Clone(s.withBPSTestEvidence(c.Request.Context(), c))
	if probeCtx.Request.URL == nil {
		probeCtx.Request.URL = &url.URL{}
	}
	probeCtx.Request.URL.Path = "/v1/responses"
	if probeCtx.Request.Header == nil {
		probeCtx.Request.Header = make(http.Header)
	}
	if scope, _ := resolveOpenAIWSExecutionScope(probeCtx, body, 0); scope == "" {
		probeCtx.Request.Header.Set("Session-Id", "account-test-"+uuid.NewString())
	}
	result, err := s.openaiGatewayService.Forward(probeCtx.Request.Context(), probeCtx, account, body)
	if err != nil {
		var failover *UpstreamFailoverError
		if errors.As(err, &failover) && failover.ClientMessage != "" {
			if failover.Reason == ExcelBPSRateLimitedReason && failover.StatusCode == http.StatusTooManyRequests {
				return s.sendHTTPErrorAndEnd(c, failover.StatusCode, failover.ClientMessage)
			}
			return s.sendErrorAndEnd(c, failover.ClientMessage)
		}
		var local *excelBPSForwardError
		if errors.As(err, &local) && strings.HasPrefix(local.code, "basispoints_auth_") {
			var payload struct {
				Error struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if json.Unmarshal(probe.Body.Bytes(), &payload) == nil && payload.Error.Message != "" {
				return s.sendErrorAndEnd(c, local.Error()+": "+payload.Error.Message)
			}
		}
		return s.sendErrorAndEnd(c, err.Error())
	}
	var answer strings.Builder
	completed := false
	for _, line := range strings.Split(probe.Body.String(), "\n") {
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var event map[string]any
		if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event) != nil {
			continue
		}
		switch event["type"] {
		case "response.output_text.delta":
			if delta, ok := event["delta"].(string); ok {
				_, _ = answer.WriteString(delta)
				s.sendEvent(c, TestEvent{Type: "content", Text: delta})
			}
		case "response.completed":
			completed = true
		}
	}
	if result == nil || result.ClientDisconnect {
		return s.sendErrorAndEnd(c, "Responses gateway test response was interrupted")
	}
	if !completed {
		return s.sendErrorAndEnd(c, "Responses gateway test response ended before completion")
	}
	if strings.TrimSpace(answer.String()) == "" {
		return s.sendErrorAndEnd(c, "Responses gateway returned empty output")
	}
	s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
	return nil
}

func (s *AccountTestService) testExcelBPSImages(c *gin.Context, ctx context.Context, account *Account, parsed *OpenAIImagesRequest, upstreamModel string) (bool, error) {
	if excelBPSImagesUnsupportedReason(parsed) != "" {
		return false, nil
	}
	s.sendEvent(c, TestEvent{Type: "content", Text: fmt.Sprintf("Calling Excel BPS /images/generations; image model: %s\n", upstreamModel)})
	probe := httptest.NewRecorder()
	probeCtx, _ := gin.CreateTestContext(probe)
	probeCtx.Request = c.Request.Clone(ctx)
	_, fallback, err := s.openaiGatewayService.forwardExcelBPSImages(ctx, probeCtx, account, parsed, parsed.Model, upstreamModel, time.Now())
	if fallback {
		s.sendEvent(c, TestEvent{Type: "content", Text: "Excel BPS rejected this request format; user requests fall back to Codex, testing Codex\n"})
		return false, nil
	}
	if err != nil {
		var upErr *OpenAIImagesUpstreamError
		if errors.As(err, &upErr) {
			return true, s.sendErrorAndEnd(c, upErr.clientMessage())
		}
		var failover *UpstreamFailoverError
		if errors.As(err, &failover) && failover.ClientMessage != "" {
			return true, s.sendErrorAndEnd(c, failover.ClientMessage)
		}
		return true, s.sendErrorAndEnd(c, err.Error())
	}
	results, err := parseCodexDirectImagesResponse(probe.Body.Bytes())
	if err != nil {
		return true, s.sendErrorAndEnd(c, fmt.Sprintf("Failed to parse Excel BPS image response: %s", err.Error()))
	}
	for _, item := range results {
		if item.RevisedPrompt != "" {
			s.sendEvent(c, TestEvent{Type: "content", Text: item.RevisedPrompt})
		}
		mimeType := openAIImageOutputMIMEType(item.OutputFormat)
		s.sendEvent(c, TestEvent{Type: "image", ImageURL: "data:" + mimeType + ";base64," + item.Result, MimeType: mimeType})
	}
	s.sendEvent(c, TestEvent{Type: "test_complete", Success: true})
	return true, nil
}

func (s *AccountTestService) sendHTTPErrorAndEnd(c *gin.Context, status int, message string) error {
	s.sendEvent(c, TestEvent{Type: "upstream_response", UpstreamStatus: status})
	return s.sendErrorAndEnd(c, message)
}

func buildExcelBPSAccountTestBody(model, prompt string) ([]byte, error) {
	return json.Marshal(map[string]any{
		"model": model, "stream": true, "store": false,
		"input": []any{map[string]any{"type": "message", "role": "user", "content": []any{
			map[string]any{"type": "input_text", "text": promptOrDefault(prompt)},
		}}},
		"reasoning": map[string]any{"effort": "medium"},
	})
}
