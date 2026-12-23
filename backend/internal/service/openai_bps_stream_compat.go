package service

import (
	"context"

	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

func IsSuccessfulStreamTerminal(payload []byte) bool {
	if !gjson.ValidBytes(payload) {
		return false
	}
	typ := gjson.GetBytes(payload, "type").String()
	if typ != "response.completed" && typ != "response.done" {
		return false
	}
	return gjson.GetBytes(payload, "response.status").String() == "completed"
}

func MarkOpsStreamCompleted(c *gin.Context, accountID int64) {
	if c != nil {
		c.Set("ops_stream_completed", accountID)
	}
}

type apiKeyAdmissionOwnerContextKey struct{}

func WithAPIKeyAdmissionOwner(ctx context.Context) context.Context {
	return context.WithValue(ctx, apiKeyAdmissionOwnerContextKey{}, true)
}

func HasAPIKeyAdmissionOwner(ctx context.Context) bool {
	return ctx != nil && ctx.Value(apiKeyAdmissionOwnerContextKey{}) == true
}
