package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type OpenAIReloginHandler struct {
	svc *service.OpenAIReloginService
}

func NewOpenAIReloginHandler(svc *service.OpenAIReloginService) *OpenAIReloginHandler {
	return &OpenAIReloginHandler{svc: svc}
}

func (h *OpenAIReloginHandler) StartTwoFALogin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var input struct {
		service.OpenAIReloginCredentials
		CredentialTarget string `json:"credential_target"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "登录凭据格式不正确")
		return
	}
	if input.CredentialTarget != "" && input.CredentialTarget != "operations" {
		response.BadRequest(c, "登录凭据仅支持凭证运营")
		return
	}
	if err := service.ValidateOpenAITwoFALogin(input.OpenAIReloginCredentials); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if !h.svc.CredentialEncryptionConfigured() {
		response.BadRequest(c, "请先配置凭据加密，再进行 2FA 导入")
		return
	}
	job, err := h.svc.StartTwoFALogin(c.Request.Context(), input.OpenAIReloginCredentials)
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, err.Error())
		return
	}
	response.Accepted(c, job)
}

func (h *OpenAIReloginHandler) TwoFALogin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	job, ok := h.svc.TwoFALogin(c.Param("id"))
	if !ok {
		response.NotFound(c, "登录任务不存在或已过期")
		return
	}
	response.Success(c, job)
}

func (h *OpenAIReloginHandler) DeleteTwoFALogin(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	h.svc.DeleteTwoFALogin(c.Param("id"))
	response.Success(c, gin.H{"deleted": true})
}

func (h *OpenAIReloginHandler) Config(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	cfg, err := h.svc.GetConfig(c.Request.Context())
	if err != nil {
		response.Error(c, http.StatusServiceUnavailable, "无法读取重登服务配置")
		return
	}
	response.Success(c, cfg)
}

func (h *OpenAIReloginHandler) SaveConfig(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 32<<10)
	var cfg service.OpenAIReloginConfig
	if err := c.ShouldBindJSON(&cfg); err != nil {
		response.BadRequest(c, "重登服务配置格式不正确")
		return
	}
	saved, err := h.svc.SaveConfig(c.Request.Context(), cfg)
	if err != nil {
		response.BadRequest(c, "无法保存重登服务配置，请检查地址与请求头")
		return
	}
	response.Success(c, saved)
}

func (h *OpenAIReloginHandler) CredentialEncryption(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.Success(c, gin.H{"configured": h.svc.CredentialEncryptionConfigured(), "source": "server_config"})
}

func (h *OpenAIReloginHandler) SaveCredentialConfig(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	accountID, ok := parseSIWCAccountID(c)
	if !ok {
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	var input service.OpenAIReloginCredentials
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "重登凭据格式不正确")
		return
	}
	if !h.svc.CredentialEncryptionConfigured() {
		response.BadRequest(c, "凭据加密存储不可用")
		return
	}
	config, err := h.svc.SaveCredentialConfig(c.Request.Context(), accountID, input)
	if err != nil {
		response.Error(c, http.StatusBadRequest, err.Error())
		return
	}
	response.Success(c, config)
}
