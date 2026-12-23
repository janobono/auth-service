package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/security"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

type handler struct {
	dependencies Dependencies
}

var _ openapi.ServerInterface = (*handler)(nil)

func NewHandler(dependencies Dependencies) openapi.ServerInterface {
	return &handler{dependencies}
}

// (GET /livez)
func (h *handler) Livez(ctx *gin.Context) {
	status := "UP"
	ctx.JSON(http.StatusOK, openapi.HealthStatus{Status: &status})
}

// (GET /readyz)
func (h *handler) Readyz(ctx *gin.Context) {
	status := "READY"
	ctx.JSON(http.StatusOK, openapi.HealthStatus{Status: &status})
}

// (GET /.well-known/jwks.json)
func (h *handler) GetJwks(ctx *gin.Context) {
	jwks, err := h.dependencies.JwkService().GetJwks(ctx.Request.Context())
	respond(ctx, http.StatusOK, jwks, err)
}

// bindBody reads the JSON body and responds with an error when it is not valid.
func bindBody(ctx *gin.Context, data any) bool {
	err := ctx.ShouldBindJSON(data)
	if errors.Is(err, openapi_types.ErrValidationEmail) {
		RespondWithError(ctx, http.StatusBadRequest, openapi.INVALIDFIELD, "'email' invalid format")
		return false
	}
	if err != nil {
		RespondWithError(ctx, http.StatusBadRequest, openapi.INVALIDBODY, "Invalid request body")
		return false
	}
	return true
}

type field struct {
	name, value string
}

// notBlank responds with an error for the first blank field.
func notBlank(ctx *gin.Context, fields ...field) bool {
	for _, f := range fields {
		if strings.TrimSpace(f.value) == "" {
			RespondWithError(ctx, http.StatusBadRequest, openapi.INVALIDFIELD, fmt.Sprintf("'%s' must not be blank", f.name))
			return false
		}
	}
	return true
}

// principal returns the user set by the security middleware.
func principal(ctx *gin.Context) (*openapi.UserDetail, bool) {
	user, ok := security.ContextPrincipal(ctx.Request.Context())
	if !ok {
		RespondWithError(ctx, http.StatusUnauthorized, openapi.UNAUTHORIZED, "Unauthorized")
	}
	return user, ok
}

func respond(ctx *gin.Context, statusCode int, result any, err error) {
	if err != nil {
		RespondWithServiceError(ctx, err)
		return
	}
	ctx.JSON(statusCode, result)
}

func respondEmpty(ctx *gin.Context, err error) {
	if err != nil {
		RespondWithServiceError(ctx, err)
		return
	}
	ctx.Status(http.StatusOK)
}

func toPageable(page, size *int, sort *string, defaultSort string) *common.Pageable {
	return common.NewPageable(toInt32(page), toInt32(size), common.PtrToString(sort), defaultSort)
}

// toInt32 returns -1, which stands for the default, for missing and too large values.
func toInt32(value *int) int32 {
	if value == nil || int(int32(*value)) != *value {
		return -1
	}
	return int32(*value)
}
