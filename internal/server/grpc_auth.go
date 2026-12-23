package server

import (
	"context"
	"net/mail"
	"strings"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/generated/proto/auth"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/security"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"google.golang.org/grpc/codes"
)

type authServer struct {
	auth.UnimplementedAuthServiceServer
	dependencies Dependencies
}

var _ auth.AuthServiceServer = (*authServer)(nil)

func NewAuthServer(dependencies Dependencies) auth.AuthServiceServer {
	return &authServer{dependencies: dependencies}
}

func (s *authServer) GetUser(ctx context.Context, _ *auth.GetUserRequest) (*auth.GetUserResponse, error) {
	principal, ok := security.ContextPrincipal(ctx)
	if !ok {
		return nil, grpcError(codes.Unauthenticated, openapi.UNAUTHORIZED, "Unauthorized")
	}

	detail := toProtoUser(principal)
	return &auth.GetUserResponse{
		Id:          detail.Id,
		Email:       detail.Email,
		CreatedAt:   detail.CreatedAt,
		Confirmed:   detail.Confirmed,
		Enabled:     detail.Enabled,
		Authorities: detail.Authorities,
		Attributes:  detail.Attributes,
	}, nil
}

func (s *authServer) Refresh(ctx context.Context, request *auth.RefreshRequest) (*auth.RefreshResponse, error) {
	if strings.TrimSpace(request.GetRefreshToken()) == "" {
		return nil, grpcError(codes.InvalidArgument, openapi.INVALIDFIELD, "'refresh_token' must not be blank")
	}

	result, err := s.dependencies.AuthService().RefreshToken(ctx, request.GetRefreshToken())
	if err != nil {
		return nil, grpcServiceError(err)
	}

	return &auth.RefreshResponse{
		RefreshToken: common.PtrToString(result.RefreshToken),
		AccessToken:  common.PtrToString(result.AccessToken),
	}, nil
}

func (s *authServer) SignIn(ctx context.Context, request *auth.SignInRequest) (*auth.SignInResponse, error) {
	if strings.TrimSpace(request.GetEmail()) == "" {
		return nil, grpcError(codes.InvalidArgument, openapi.INVALIDFIELD, "'email' must not be blank")
	}
	if _, err := mail.ParseAddress(request.GetEmail()); err != nil {
		return nil, grpcError(codes.InvalidArgument, openapi.INVALIDFIELD, "'email' invalid format")
	}
	if strings.TrimSpace(request.GetPassword()) == "" {
		return nil, grpcError(codes.InvalidArgument, openapi.INVALIDFIELD, "'password' must not be blank")
	}

	result, err := s.dependencies.AuthService().SignIn(ctx, &openapi.SignIn{
		Email:    openapi_types.Email(request.GetEmail()),
		Password: request.GetPassword(),
	})
	if err != nil {
		return nil, grpcServiceError(err)
	}

	return &auth.SignInResponse{
		RefreshToken: common.PtrToString(result.RefreshToken),
		AccessToken:  common.PtrToString(result.AccessToken),
	}, nil
}
