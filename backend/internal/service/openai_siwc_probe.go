package service

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (s *AccountTestService) testSIWCAccountConnection(c *gin.Context, account *Account, modelID string) error {
	if s.openaiGatewayService == nil {
		return s.sendErrorAndEnd(c, "SIWC gateway is unavailable")
	}
	if isOpenAIImageModel(modelID) {
		return s.sendErrorAndEnd(c, "SIWC does not support image generation; select Codex for this account")
	}
	token, _, err := s.openaiGatewayService.GetAccessToken(c.Request.Context(), account)
	if err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}
	payloadBytes, err := json.Marshal(createOpenAITestPayload(modelID, false))
	if err != nil {
		return s.sendErrorAndEnd(c, "Failed to create SIWC request")
	}
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	c.Writer.Header().Set("X-Accel-Buffering", "no")
	c.Writer.Flush()
	s.sendEvent(c, TestEvent{Type: "test_start", Model: modelID})
	req, err := s.openaiGatewayService.buildSIWCRequest(c.Request.Context(), c, payloadBytes, token)
	if err != nil {
		return s.sendErrorAndEnd(c, err.Error())
	}
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	resp, err := s.openaiGatewayService.doOpenAIUpstream(req, proxyURL, account)
	if err != nil {
		return s.sendErrorAndEnd(c, fmt.Sprintf("Request failed: %s", err.Error()))
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return s.sendErrorAndEnd(c, fmt.Sprintf("API returned %d: %s", resp.StatusCode, string(body)))
	}
	return s.processOpenAIStream(c, resp.Body)
}
