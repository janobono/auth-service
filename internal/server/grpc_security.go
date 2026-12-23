package server

import (
	"context"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/generated/proto/auth"
	"github.com/janobono/auth-service/generated/proto/user"
	"github.com/janobono/auth-service/internal/security"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
)

// grpcSecurityInterceptor checks the access token from the authorization metadata.
// Methods that are not listed are rejected, so a new one can't be left open by mistake.
func grpcSecurityInterceptor(dependencies Dependencies) grpc.UnaryServerInterceptor {
	public := map[string]bool{
		auth.AuthService_Refresh_FullMethodName: true,
		auth.AuthService_SignIn_FullMethodName:  true,
	}
	read := readAuthorities(dependencies.ServerConfig().SecurityConfig)
	secured := map[string][]string{
		auth.AuthService_GetUser_FullMethodName:     nil, // any signed-in user
		user.UserService_GetUser_FullMethodName:     read,
		user.UserService_SearchUsers_FullMethodName: read,
	}

	return func(ctx context.Context, request any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
		if public[info.FullMethod] {
			return handler(ctx, request)
		}

		authorities, ok := secured[info.FullMethod]
		if !ok {
			return nil, grpcError(codes.PermissionDenied, openapi.FORBIDDEN, "Forbidden")
		}

		authorization := ""
		if values := metadata.ValueFromIncomingContext(ctx, "authorization"); len(values) > 0 {
			authorization = values[0]
		}

		principal, err := authenticate(ctx, dependencies, authorization, authorities...)
		if err != nil {
			return nil, grpcServiceError(err)
		}

		return handler(security.WithPrincipal(ctx, principal), request)
	}
}
