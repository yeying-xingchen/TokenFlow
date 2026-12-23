package admin

import (
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type PelicanQuestionBankHandler struct {
	svc *service.AccountTestService
}

func NewPelicanQuestionBankHandler(svc *service.AccountTestService) *PelicanQuestionBankHandler {
	return &PelicanQuestionBankHandler{svc: svc}
}

func (h *PelicanQuestionBankHandler) Get(c *gin.Context) {
	bank, err := h.svc.PelicanQuestionBank(c.Request.Context(), time.Time{})
	if err != nil {
		response.InternalError(c, "Failed to load pelican question bank")
		return
	}
	response.Success(c, bank)
}

func (h *PelicanQuestionBankHandler) Update(c *gin.Context) {
	var input service.PelicanQuestionBank
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "invalid request body")
		return
	}
	bank, err := h.svc.UpdatePelicanQuestionBank(c.Request.Context(), input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, bank)
}
