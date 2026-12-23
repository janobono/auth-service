package server

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
)

func RespondWithError(ctx *gin.Context, statusCode int, code openapi.ErrorCode, message string) {
	if statusCode >= 500 {
		slog.Error("Server error", "status", statusCode, "error_code", code, "message", message, "request_id", requestID(ctx))
	} else {
		slog.Warn("Client error", "status", statusCode, "error_code", code, "message", message, "request_id", requestID(ctx))
	}

	ctx.AbortWithStatusJSON(statusCode, openapi.ErrorMessage{
		Code:      &code,
		Message:   &message,
		Timestamp: new(time.Now().UTC()),
	})
}

func RespondWithServiceError(ctx *gin.Context, err error) {
	if serviceError, ok := errors.AsType[*common.ServiceError](err); ok {
		RespondWithError(ctx, serviceError.Status, openapi.ErrorCode(serviceError.Code), serviceError.Message)
		return
	}

	slog.Error("Unhandled error", "error", err, "request_id", requestID(ctx))
	RespondWithError(ctx, http.StatusInternalServerError, openapi.UNKNOWN, "unexpected server error")
}

func requestID(ctx *gin.Context) string {
	if ctx.Request == nil {
		return ""
	}
	return ctx.GetHeader("X-Request-ID")
}
