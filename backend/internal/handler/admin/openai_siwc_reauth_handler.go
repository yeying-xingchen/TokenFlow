package admin

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type OpenAISIWCReauthHandler struct {
	service *service.OpenAISIWCReauthService
}

func NewOpenAISIWCReauthHandler(service *service.OpenAISIWCReauthService) *OpenAISIWCReauthHandler {
	return &OpenAISIWCReauthHandler{service: service}
}

func (h *OpenAISIWCReauthHandler) requireWorker(c *gin.Context) bool {
	configured, valid := h.service.WorkerAuthentication(strings.TrimSpace(c.GetHeader("X-OpenAI-Reauth-Worker-Token")))
	if !configured {
		response.Error(c, http.StatusServiceUnavailable, "OpenAI re-auth worker is not configured")
		c.Abort()
		return false
	}
	if !valid {
		response.Unauthorized(c, "invalid OpenAI re-auth worker token")
		c.Abort()
		return false
	}
	return true
}

func (h *OpenAISIWCReauthHandler) Claim(c *gin.Context) {
	if !h.requireWorker(c) {
		return
	}
	var input struct {
		WorkerID string `json:"worker_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid worker request")
		return
	}
	claim, err := h.service.ClaimTask(c.Request.Context(), input.WorkerID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, claim)
}

func (h *OpenAISIWCReauthHandler) RuntimeSettings(c *gin.Context) {
	if !h.requireWorker(c) {
		return
	}
	concurrency := 1
	if value, err := strconv.Atoi(os.Getenv("OPENAI_REAUTH_CONCURRENCY")); err == nil && value >= 1 && value <= 16 {
		concurrency = value
	}
	response.Success(c, gin.H{"worker_concurrency": concurrency})
}

func (h *OpenAISIWCReauthHandler) ClaimSessionExport(c *gin.Context) {
	if !h.requireWorker(c) {
		return
	}
	response.Success(c, nil)
}

func (h *OpenAISIWCReauthHandler) ClaimTOTP(c *gin.Context) {
	if !h.requireWorker(c) {
		return
	}
	response.Success(c, nil)
}

func (h *OpenAISIWCReauthHandler) Progress(c *gin.Context) {
	if !h.requireWorker(c) {
		return
	}
	taskID, ok := parseSIWCReauthTaskID(c)
	if !ok {
		return
	}
	var input struct {
		WorkerID string `json:"worker_id" binding:"required"`
		Stage    string `json:"stage" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid worker progress")
		return
	}
	if err := h.service.UpdateStage(c.Request.Context(), taskID, input.WorkerID, input.Stage); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"accepted": true})
}

func (h *OpenAISIWCReauthHandler) Callback(c *gin.Context) {
	if !h.requireWorker(c) {
		return
	}
	taskID, ok := parseSIWCReauthTaskID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var input struct {
		WorkerID    string `json:"worker_id" binding:"required"`
		CallbackURL string `json:"callback_url" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid worker callback")
		return
	}
	task, err := h.service.SubmitCallback(c.Request.Context(), taskID, input.WorkerID, input.CallbackURL)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, task)
}

func (h *OpenAISIWCReauthHandler) Fail(c *gin.Context) {
	if !h.requireWorker(c) {
		return
	}
	taskID, ok := parseSIWCReauthTaskID(c)
	if !ok {
		return
	}
	var input struct {
		WorkerID string `json:"worker_id" binding:"required"`
		Reason   string `json:"reason"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid worker failure")
		return
	}
	if err := h.service.FailTask(c.Request.Context(), taskID, input.WorkerID, input.Reason); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"accepted": true})
}

func parseSIWCReauthTaskID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("task_id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid task ID")
		return 0, false
	}
	return id, true
}
