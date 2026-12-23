package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/service"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// (GET /authorities)
func (h *handler) GetAuthorities(ctx *gin.Context, params openapi.GetAuthoritiesParams) {
	page, err := h.dependencies.AuthorityService().GetAuthorities(
		ctx.Request.Context(),
		&service.SearchAuthorityCriteria{SearchField: common.PtrToString(params.SearchField)},
		toPageable(params.Page, params.Size, params.Sort, "authority ASC"),
	)
	if err != nil {
		RespondWithServiceError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, openapi.AuthorityPage{
		Page:          &page.Pageable.Page,
		Size:          &page.Pageable.Size,
		Sort:          &page.Pageable.Sort,
		TotalElements: &page.TotalElements,
		TotalPages:    &page.TotalPages,
		Content:       &page.Content,
	})
}

// (POST /authorities)
func (h *handler) AddAuthority(ctx *gin.Context) {
	var data openapi.AuthorityData
	if !bindBody(ctx, &data) || !notBlank(ctx, field{"authority", data.Authority}) {
		return
	}

	authority, err := h.dependencies.AuthorityService().AddAuthority(ctx.Request.Context(), &data)
	respond(ctx, http.StatusCreated, authority, err)
}

// (DELETE /authorities/{id})
func (h *handler) DeleteAuthority(ctx *gin.Context, id openapi_types.UUID) {
	respondEmpty(ctx, h.dependencies.AuthorityService().DeleteAuthority(ctx.Request.Context(), id))
}

// (GET /authorities/{id})
func (h *handler) GetAuthority(ctx *gin.Context, id openapi_types.UUID) {
	authority, err := h.dependencies.AuthorityService().GetAuthority(ctx.Request.Context(), id)
	respond(ctx, http.StatusOK, authority, err)
}

// (PUT /authorities/{id})
func (h *handler) SetAuthority(ctx *gin.Context, id openapi_types.UUID) {
	var data openapi.AuthorityData
	if !bindBody(ctx, &data) || !notBlank(ctx, field{"authority", data.Authority}) {
		return
	}

	authority, err := h.dependencies.AuthorityService().SetAuthority(ctx.Request.Context(), id, &data)
	respond(ctx, http.StatusOK, authority, err)
}
