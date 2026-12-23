package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/generated/proto/auth"
	"github.com/janobono/auth-service/generated/proto/user"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/security"
	"github.com/janobono/auth-service/internal/service"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestAuthenticate(t *testing.T) {
	dbErr := errors.New("connection refused")
	reader := testUser(true, "reader")

	for name, tt := range map[string]struct {
		authorization             string
		user                      *openapi.UserDetail
		keyErr, parseErr, userErr error
		authorities               []string
		wantStatus                int // 0 = success, 500 = not a ServiceError
	}{
		"signed-in user":      {authorization: "Bearer token", user: reader},
		"scheme in lowercase": {authorization: "bearer token", user: reader},
		"matching authority":  {authorization: "Bearer token", user: reader, authorities: []string{"writer", "reader"}},
		"missing authority":   {authorization: "Bearer token", user: reader, authorities: []string{"writer"}, wantStatus: http.StatusForbidden},
		"no authorities":      {authorization: "Bearer token", user: testUser(true), authorities: []string{"reader"}, wantStatus: http.StatusForbidden},
		"disabled user":       {authorization: "Bearer token", user: testUser(false, "reader"), wantStatus: http.StatusForbidden},
		"missing header":      {wantStatus: http.StatusUnauthorized},
		"other scheme":        {authorization: "Basic token", wantStatus: http.StatusUnauthorized},
		"no token":            {authorization: "Bearer ", wantStatus: http.StatusUnauthorized},
		"invalid token":       {authorization: "Bearer token", parseErr: errors.New("token is expired"), wantStatus: http.StatusUnauthorized},
		"deleted user":        {authorization: "Bearer token", userErr: common.NewServiceError(http.StatusNotFound, "NOT_FOUND", "user not found"), wantStatus: http.StatusUnauthorized},
		"active key failure":  {authorization: "Bearer token", keyErr: dbErr, wantStatus: http.StatusInternalServerError},
		"key lookup failure":  {authorization: "Bearer token", parseErr: fmt.Errorf("error parsing token: %w: %w", service.ErrKeyLookup, dbErr), wantStatus: http.StatusInternalServerError},
		"user load failure":   {authorization: "Bearer token", userErr: dbErr, wantStatus: http.StatusInternalServerError},
	} {
		t.Run(name, func(t *testing.T) {
			dependencies := stubDependencies{
				jwtService:  stubJwtService{id: &openapi_types.UUID{1}, keyErr: tt.keyErr, parseErr: tt.parseErr},
				userService: stubUserService{user: tt.user, err: tt.userErr},
			}

			result, err := authenticate(t.Context(), dependencies, tt.authorization, tt.authorities...)

			if tt.wantStatus == 0 {
				require.NoError(t, err)
				require.Equal(t, tt.user, result)
				return
			}
			require.Error(t, err)
			require.Nil(t, result)
			serviceError, ok := errors.AsType[*common.ServiceError](err)
			if tt.wantStatus == http.StatusInternalServerError {
				require.False(t, ok)
				return
			}
			require.True(t, ok)
			require.Equal(t, tt.wantStatus, serviceError.Status)
		})
	}
}

func TestGrpcSecurityInterceptor(t *testing.T) {
	const token = "Bearer token"

	for _, tt := range []struct {
		name, method, authorization string
		user                        *openapi.UserDetail
		code                        codes.Code
	}{
		{"sign in is public", auth.AuthService_SignIn_FullMethodName, "", nil, codes.OK},
		{"refresh is public", auth.AuthService_Refresh_FullMethodName, "", nil, codes.OK},
		{"own detail needs a token", auth.AuthService_GetUser_FullMethodName, "", nil, codes.Unauthenticated},
		{"own detail needs no authority", auth.AuthService_GetUser_FullMethodName, token, testUser(true), codes.OK},
		{"users need a token", user.UserService_SearchUsers_FullMethodName, "", nil, codes.Unauthenticated},
		{"users need an authority", user.UserService_SearchUsers_FullMethodName, token, testUser(true), codes.PermissionDenied},
		{"reader reads users", user.UserService_GetUser_FullMethodName, token, testUser(true, "reader"), codes.OK},
		{"writer reads users", user.UserService_GetUser_FullMethodName, token, testUser(true, "writer"), codes.OK},
		{"unknown method", "/auth.AuthService/Other", token, testUser(true, "writer"), codes.PermissionDenied},
	} {
		t.Run(tt.name, func(t *testing.T) {
			interceptor := grpcSecurityInterceptor(stubDependencies{
				serverConfig: authTestServerConfig("/"),
				jwtService:   stubJwtService{id: &openapi_types.UUID{1}},
				userService:  stubUserService{user: tt.user},
			})

			ctx := t.Context()
			if tt.authorization != "" {
				ctx = metadata.NewIncomingContext(ctx, metadata.Pairs("authorization", tt.authorization))
			}

			called := false
			_, err := interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: tt.method}, func(ctx context.Context, _ any) (any, error) {
				called = true
				principal, ok := security.ContextPrincipal(ctx)
				require.Equal(t, tt.user != nil, ok)
				require.Equal(t, tt.user, principal)
				return nil, nil
			})

			require.Equal(t, tt.code, status.Code(err))
			require.Equal(t, tt.code == codes.OK, called)
		})
	}
}

func testUser(enabled bool, authorities ...string) *openapi.UserDetail {
	details := make([]openapi.AuthorityDetail, len(authorities))
	for i := range authorities {
		details[i] = openapi.AuthorityDetail{Authority: &authorities[i]}
	}
	return &openapi.UserDetail{Id: &openapi_types.UUID{1}, Enabled: &enabled, Authorities: &details}
}

type stubJwtService struct {
	service.JwtService
	id       *openapi_types.UUID
	keyErr   error
	parseErr error
}

func (s stubJwtService) GetAccessJwtToken(context.Context) (*security.JwtToken, error) {
	return nil, s.keyErr
}

func (s stubJwtService) ParseAuthToken(context.Context, *security.JwtToken, string) (*openapi_types.UUID, []string, error) {
	return s.id, nil, s.parseErr
}

type stubUserService struct {
	service.UserService
	user *openapi.UserDetail
	err  error
}

func (s stubUserService) GetUser(context.Context, openapi_types.UUID) (*openapi.UserDetail, error) {
	return s.user, s.err
}
