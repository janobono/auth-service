package security

import (
	"context"

	"github.com/janobono/auth-service/generated/openapi"
)

type principalKey struct{}

func WithPrincipal(ctx context.Context, principal *openapi.UserDetail) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

func ContextPrincipal(ctx context.Context) (*openapi.UserDetail, bool) {
	principal, ok := ctx.Value(principalKey{}).(*openapi.UserDetail)
	return principal, ok && principal != nil
}
