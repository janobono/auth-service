package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/service"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// (GET /users)
func (h *handler) GetUsers(ctx *gin.Context, params openapi.GetUsersParams) {
	criteria := &service.SearchUserCriteria{
		SearchField: common.PtrToString(params.SearchField),
		Email:       common.PtrToString(params.Email),
	}
	if params.Attributes != nil {
		criteria.AttributeKeys = *params.Attributes
	}

	page, err := h.dependencies.UserService().GetUsers(
		ctx.Request.Context(),
		criteria,
		toPageable(params.Page, params.Size, params.Sort, "email ASC"),
	)
	if err != nil {
		RespondWithServiceError(ctx, err)
		return
	}

	ctx.JSON(http.StatusOK, openapi.UserPage{
		Page:          &page.Pageable.Page,
		Size:          &page.Pageable.Size,
		Sort:          &page.Pageable.Sort,
		TotalElements: &page.TotalElements,
		TotalPages:    &page.TotalPages,
		Content:       &page.Content,
	})
}

// (POST /users)
func (h *handler) AddUser(ctx *gin.Context) {
	var data openapi.UserData
	if !bindBody(ctx, &data) || !notBlank(ctx, field{"email", string(data.Email)}) {
		return
	}

	user, err := h.dependencies.UserService().AddUser(ctx.Request.Context(), &data)
	respond(ctx, http.StatusCreated, user, err)
}

// (DELETE /users/{id})
func (h *handler) DeleteUser(ctx *gin.Context, id openapi_types.UUID) {
	userDetail, ok := principal(ctx)
	if !ok {
		return
	}

	respondEmpty(ctx, h.dependencies.UserService().DeleteUser(ctx.Request.Context(), userDetail, id))
}

// (GET /users/{id})
func (h *handler) GetUser(ctx *gin.Context, id openapi_types.UUID) {
	user, err := h.dependencies.UserService().GetUser(ctx.Request.Context(), id)
	respond(ctx, http.StatusOK, user, err)
}

// (PATCH /users/{id}/attributes)
func (h *handler) SetAttributes(ctx *gin.Context, id openapi_types.UUID) {
	var data openapi.UserAttributesData
	if !bindBody(ctx, &data) {
		return
	}

	userDetail, ok := principal(ctx)
	if !ok {
		return
	}

	user, err := h.dependencies.UserService().SetAttributes(ctx.Request.Context(), userDetail, id, &data)
	respond(ctx, http.StatusOK, user, err)
}

// (PATCH /users/{id}/authorities)
func (h *handler) SetAuthorities(ctx *gin.Context, id openapi_types.UUID) {
	var data openapi.UserAuthoritiesData
	if !bindBody(ctx, &data) {
		return
	}

	userDetail, ok := principal(ctx)
	if !ok {
		return
	}

	user, err := h.dependencies.UserService().SetAuthorities(ctx.Request.Context(), userDetail, id, &data)
	respond(ctx, http.StatusOK, user, err)
}

// (PATCH /users/{id}/confirm)
func (h *handler) SetConfirmed(ctx *gin.Context, id openapi_types.UUID) {
	var data openapi.BooleanValue
	if !bindBody(ctx, &data) {
		return
	}

	userDetail, ok := principal(ctx)
	if !ok {
		return
	}

	user, err := h.dependencies.UserService().SetConfirmed(ctx.Request.Context(), userDetail, id, &data)
	respond(ctx, http.StatusOK, user, err)
}

// (PATCH /users/{id}/email)
func (h *handler) SetEmail(ctx *gin.Context, id openapi_types.UUID) {
	var data openapi.UserEmailData
	if !bindBody(ctx, &data) || !notBlank(ctx, field{"email", string(data.Email)}) {
		return
	}

	userDetail, ok := principal(ctx)
	if !ok {
		return
	}

	user, err := h.dependencies.UserService().SetEmail(ctx.Request.Context(), userDetail, id, &data)
	respond(ctx, http.StatusOK, user, err)
}

// (PATCH /users/{id}/enable)
func (h *handler) SetEnabled(ctx *gin.Context, id openapi_types.UUID) {
	var data openapi.BooleanValue
	if !bindBody(ctx, &data) {
		return
	}

	userDetail, ok := principal(ctx)
	if !ok {
		return
	}

	user, err := h.dependencies.UserService().SetEnabled(ctx.Request.Context(), userDetail, id, &data)
	respond(ctx, http.StatusOK, user, err)
}
