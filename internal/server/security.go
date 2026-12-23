package server

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/config"
	"github.com/janobono/auth-service/internal/security"
	"github.com/janobono/auth-service/internal/service"
)

// readAuthorities may read, so writers are included.
func readAuthorities(securityConfig *config.SecurityConfig) []string {
	return slices.Concat(securityConfig.ReadAuthorities, securityConfig.WriteAuthorities)
}

// authenticate resolves the user of an Authorization header value. Used by both
// HTTP and gRPC. Any of the authorities is enough; none means any signed-in user.
//
// Only a bad token is a 401. Clients drop the session on it, so our own failures
// (e.g. the database is down) must stay server errors.
func authenticate(ctx context.Context, dependencies Dependencies, authorization string, authorities ...string) (*openapi.UserDetail, error) {
	unauthorized := common.NewServiceError(http.StatusUnauthorized, string(openapi.UNAUTHORIZED), "Unauthorized")

	scheme, token, _ := strings.Cut(strings.TrimSpace(authorization), " ")
	token = strings.TrimSpace(token)
	if !strings.EqualFold(scheme, "Bearer") || token == "" {
		return nil, unauthorized
	}

	jwtToken, err := dependencies.JwtService().GetAccessJwtToken(ctx)
	if err != nil {
		return nil, err
	}

	id, _, err := dependencies.JwtService().ParseAuthToken(ctx, jwtToken, token)
	if errors.Is(err, service.ErrKeyLookup) {
		return nil, err
	}
	if err != nil {
		return nil, unauthorized
	}

	user, err := dependencies.UserService().GetUser(ctx, *id)
	if serviceError, ok := errors.AsType[*common.ServiceError](err); ok && serviceError.Status == http.StatusNotFound {
		return nil, unauthorized
	}
	if err != nil {
		return nil, err
	}

	// Disabled accounts lose access immediately, not when their tokens expire.
	if user.Enabled == nil || !*user.Enabled {
		return nil, common.NewServiceError(http.StatusForbidden, string(openapi.USERNOTENABLED), "account not enabled")
	}

	if len(authorities) > 0 && !hasAnyAuthority(user, authorities) {
		return nil, common.NewServiceError(http.StatusForbidden, string(openapi.FORBIDDEN), "Forbidden")
	}

	return user, nil
}

func hasAnyAuthority(user *openapi.UserDetail, authorities []string) bool {
	return slices.ContainsFunc(userAuthorities(user), func(authority string) bool {
		return slices.Contains(authorities, authority)
	})
}

func userAuthorities(user *openapi.UserDetail) []string {
	if user.Authorities == nil {
		return []string{}
	}

	result := make([]string, 0, len(*user.Authorities))
	for _, authority := range *user.Authorities {
		result = append(result, common.PtrToString(authority.Authority))
	}
	return result
}

// requireAny lets the request through for users with any of the authorities.
func requireAny(dependencies Dependencies, authorities ...string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		user, err := authenticate(ctx.Request.Context(), dependencies, ctx.GetHeader("Authorization"), authorities...)
		if err != nil {
			RespondWithServiceError(ctx, err)
			return
		}

		ctx.Request = ctx.Request.WithContext(security.WithPrincipal(ctx.Request.Context(), user))
		ctx.Next()
	}
}

// authenticated lets the request through for any signed-in user.
func authenticated(dependencies Dependencies) gin.HandlerFunc {
	return requireAny(dependencies)
}
