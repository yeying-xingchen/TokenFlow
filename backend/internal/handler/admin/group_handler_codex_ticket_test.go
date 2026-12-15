package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestGroupHandlerCodexTicketPreference(t *testing.T) {
	svc := newStubAdminService()
	svc.groups = []service.Group{{ID: 7, Platform: service.PlatformOpenAI, CodexTicketEnabled: true}}
	h := NewGroupHandler(svc, nil, nil)
	r := gin.New()
	r.POST("/groups", h.Create)
	r.PUT("/groups/:id", h.Update)
	r.GET("/groups/all", h.GetAll)
	request := func(method, path, body string) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		r.ServeHTTP(res, req)
		require.Equal(t, http.StatusOK, res.Code, res.Body.String())
		return res.Body.String()
	}
	request(http.MethodPost, "/groups", `{"name":"test","platform":"openai","codex_ticket_enabled":true}`)
	require.True(t, svc.createdGroups[0].CodexTicketEnabled)
	request(http.MethodPut, "/groups/7", `{"codex_ticket_enabled":false}`)
	require.NotNil(t, svc.updatedGroups[0].CodexTicketEnabled)
	require.False(t, *svc.updatedGroups[0].CodexTicketEnabled)
	request(http.MethodPut, "/groups/7", `{"name":"renamed"}`)
	require.Nil(t, svc.updatedGroups[1].CodexTicketEnabled)
	require.Contains(t, request(http.MethodGet, "/groups/all?include_inactive=true", ""), `"codex_ticket_enabled":true`)
}
