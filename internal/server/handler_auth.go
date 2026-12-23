package server

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
)

// (POST /auth/change-email)
func (h *handler) ChangeEmail(ctx *gin.Context) {
	var data openapi.ChangeEmail
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"email", string(data.Email)},
		field{"password", data.Password},
		field{"captchaText", data.CaptchaText},
		field{"captchaToken", data.CaptchaToken},
	) {
		return
	}

	user, ok := principal(ctx)
	if !ok {
		return
	}

	result, err := h.dependencies.AuthService().ChangeEmail(ctx.Request.Context(), user, &data)
	respond(ctx, http.StatusOK, result, err)
}

// (POST /auth/change-password)
func (h *handler) ChangePassword(ctx *gin.Context) {
	var data openapi.ChangePassword
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"oldPassword", data.OldPassword},
		field{"newPassword", data.NewPassword},
		field{"captchaText", data.CaptchaText},
		field{"captchaToken", data.CaptchaToken},
	) {
		return
	}

	user, ok := principal(ctx)
	if !ok {
		return
	}

	result, err := h.dependencies.AuthService().ChangePassword(ctx.Request.Context(), user, &data)
	respond(ctx, http.StatusOK, result, err)
}

// (POST /auth/change-user-attributes)
func (h *handler) ChangeUserAttributes(ctx *gin.Context) {
	var data openapi.ChangeUserAttributes
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"captchaText", data.CaptchaText},
		field{"captchaToken", data.CaptchaToken},
	) {
		return
	}

	user, ok := principal(ctx)
	if !ok {
		return
	}

	result, err := h.dependencies.AuthService().ChangeUserAttributes(ctx.Request.Context(), user, &data)
	respond(ctx, http.StatusOK, result, err)
}

// (POST /auth/confirm)
func (h *handler) Confirm(ctx *gin.Context) {
	var data openapi.Confirmation
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"token", data.Token},
	) {
		return
	}

	result, err := h.dependencies.AuthService().Confirm(ctx.Request.Context(), &data)
	respond(ctx, http.StatusOK, result, err)
}

// (POST /auth/refresh)
func (h *handler) Refresh(ctx *gin.Context) {
	var data openapi.Refresh
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"refreshToken", data.RefreshToken},
	) {
		return
	}

	result, err := h.dependencies.AuthService().RefreshToken(ctx.Request.Context(), data.RefreshToken)
	respond(ctx, http.StatusOK, result, err)
}

// (POST /auth/resend-confirmation)
func (h *handler) ResendConfirmation(ctx *gin.Context) {
	var data openapi.ResendConfirmation
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"email", string(data.Email)},
		field{"captchaText", data.CaptchaText},
		field{"captchaToken", data.CaptchaToken},
	) {
		return
	}

	respondEmpty(ctx, h.dependencies.AuthService().ResendConfirmation(ctx.Request.Context(), &data))
}

// (POST /auth/reset-password)
func (h *handler) ResetPassword(ctx *gin.Context) {
	var data openapi.ResetPassword
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"email", string(data.Email)},
		field{"captchaText", data.CaptchaText},
		field{"captchaToken", data.CaptchaToken},
	) {
		return
	}

	respondEmpty(ctx, h.dependencies.AuthService().ResetPassword(ctx.Request.Context(), &data))
}

// (POST /auth/sign-in)
func (h *handler) SignIn(ctx *gin.Context) {
	var data openapi.SignIn
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"email", string(data.Email)},
		field{"password", data.Password},
	) {
		return
	}

	result, err := h.dependencies.AuthService().SignIn(ctx.Request.Context(), &data)
	respond(ctx, http.StatusOK, result, err)
}

// (POST /auth/sign-up)
func (h *handler) SignUp(ctx *gin.Context) {
	var data openapi.SignUp
	if !bindBody(ctx, &data) {
		return
	}
	if !notBlank(ctx,
		field{"email", string(data.Email)},
		field{"password", data.Password},
		field{"captchaText", data.CaptchaText},
		field{"captchaToken", data.CaptchaToken},
	) {
		return
	}

	result, err := h.dependencies.AuthService().SignUp(ctx.Request.Context(), &data)
	respond(ctx, http.StatusCreated, result, err)
}

// (GET /auth/user-detail)
func (h *handler) GetUserDetail(ctx *gin.Context) {
	user, ok := principal(ctx)
	if !ok {
		return
	}

	ctx.JSON(http.StatusOK, user)
}
