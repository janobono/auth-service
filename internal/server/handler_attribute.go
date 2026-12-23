package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/service"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// (GET /attributes)
func (h *handler) GetAttributes(ctx *gin.Context, params openapi.GetAttributesParams) {
	page, err := h.dependencies.AttributeService().GetAttributes(
		ctx.Request.Context(),
		&service.SearchAttributeCriteria{SearchField: common.PtrToString(params.SearchField)},
		toPageable(params.Page, params.Size, params.Sort, "key ASC"),
	)
	if err != nil {
		RespondWithServiceError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, openapi.AttributePage{
		Page:          &page.Pageable.Page,
		Size:          &page.Pageable.Size,
		Sort:          &page.Pageable.Sort,
		TotalElements: &page.TotalElements,
		TotalPages:    &page.TotalPages,
		Content:       &page.Content,
	})
}

// (POST /attributes)
func (h *handler) AddAttribute(ctx *gin.Context) {
	var data openapi.AttributeData
	if !bindBody(ctx, &data) || !notBlank(ctx, field{"key", data.Key}) {
		return
	}

	attribute, err := h.dependencies.AttributeService().AddAttribute(ctx.Request.Context(), &data)
	respond(ctx, http.StatusCreated, attribute, err)
}

// (DELETE /attributes/{id})
func (h *handler) DeleteAttribute(ctx *gin.Context, id openapi_types.UUID) {
	respondEmpty(ctx, h.dependencies.AttributeService().DeleteAttribute(ctx.Request.Context(), id))
}

// (GET /attributes/{id})
func (h *handler) GetAttribute(ctx *gin.Context, id openapi_types.UUID) {
	attribute, err := h.dependencies.AttributeService().GetAttribute(ctx.Request.Context(), id)
	respond(ctx, http.StatusOK, attribute, err)
}

// (PUT /attributes/{id})
func (h *handler) SetAttribute(ctx *gin.Context, id openapi_types.UUID) {
	var data openapi.AttributeData
	if !bindBody(ctx, &data) || !notBlank(ctx, field{"key", data.Key}) {
		return
	}

	attribute, err := h.dependencies.AttributeService().SetAttribute(ctx.Request.Context(), id, &data)
	respond(ctx, http.StatusOK, attribute, err)
}
