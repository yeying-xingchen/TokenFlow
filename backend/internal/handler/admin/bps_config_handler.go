package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type BPSConfigHandler struct {
	svc *service.AccountOpsService
}

func NewBPSConfigHandler(svc *service.AccountOpsService) *BPSConfigHandler {
	return &BPSConfigHandler{svc: svc}
}

func (h *BPSConfigHandler) GetAutoConfig(c *gin.Context) {
	if h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "BPS configuration is unavailable")
		return
	}
	config, err := h.svc.GetOAuthAutoConfig(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, config)
}

func (h *BPSConfigHandler) SaveAutoConfig(c *gin.Context) {
	if h.svc == nil {
		response.Error(c, http.StatusServiceUnavailable, "BPS configuration is unavailable")
		return
	}
	var config service.OAuthAutoConfig
	if err := c.ShouldBindJSON(&config); err != nil {
		response.BadRequest(c, "Invalid BPS configuration")
		return
	}
	saved, err := h.svc.SaveOAuthAutoConfig(c.Request.Context(), config)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, saved)
}
