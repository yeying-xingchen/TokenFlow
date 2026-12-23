package service

import "github.com/gin-gonic/gin"

const OpsClientCanceledCode = "client_canceled"

func MarkOpsClientCancellation(c *gin.Context, stream bool) {
	MarkOpsStreamErrorValue(c, OpsStreamError{
		ErrType:        "client_canceled",
		Code:           OpsClientCanceledCode,
		Message:        "Client canceled the request",
		IntendedStatus: 499,
		RequestScoped:  true,
		NonStream:      !stream,
	})
}
