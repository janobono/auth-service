package server

import (
	"context"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/generated/proto/user"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type userServer struct {
	user.UnimplementedUserServiceServer
	dependencies Dependencies
}

var _ user.UserServiceServer = (*userServer)(nil)

func NewUserServer(dependencies Dependencies) user.UserServiceServer {
	return &userServer{dependencies: dependencies}
}

func (s *userServer) SearchUsers(ctx context.Context, request *user.SearchUsersRequest) (*user.SearchUsersResponse, error) {
	page, err := s.dependencies.UserService().GetUsers(ctx,
		&service.SearchUserCriteria{
			SearchField:   request.GetSearchField(),
			Email:         request.GetEmail(),
			AttributeKeys: request.GetAttributeKeys(),
		},
		common.NewPageable(request.GetPage().GetPage(), request.GetPage().GetSize(), request.GetPage().GetSort(), "email ASC"),
	)
	if err != nil {
		return nil, grpcServiceError(err)
	}

	data := make([]*user.UserDetail, len(page.Content))
	for i := range page.Content {
		data[i] = toProtoUser(&page.Content[i])
	}

	return &user.SearchUsersResponse{
		Page: &user.PageDetail{
			Page:          page.Pageable.Page,
			Size:          page.Pageable.Size,
			Sort:          page.Pageable.Sort,
			TotalPages:    page.TotalPages,
			TotalElements: page.TotalElements,
			First:         page.First,
			Last:          page.Last,
			Empty:         page.Empty,
		},
		Data: data,
	}, nil
}

func (s *userServer) GetUser(ctx context.Context, request *user.GetUserRequest) (*user.GetUserResponse, error) {
	id, err := common.StringToOpenapiUUID(request.GetId())
	if err != nil {
		return nil, grpcError(codes.InvalidArgument, openapi.INVALIDFIELD, "'id' must be a UUID")
	}

	userDetail, err := s.dependencies.UserService().GetUser(ctx, *id)
	if err != nil {
		return nil, grpcServiceError(err)
	}

	return &user.GetUserResponse{Data: toProtoUser(userDetail)}, nil
}

func toProtoUser(userDetail *openapi.UserDetail) *user.UserDetail {
	result := &user.UserDetail{
		Email:       common.EmailToString(userDetail.Email),
		Authorities: userAuthorities(userDetail),
		Attributes:  map[string]string{},
	}
	if userDetail.Id != nil {
		result.Id = userDetail.Id.String()
	}
	if userDetail.CreatedAt != nil {
		result.CreatedAt = timestamppb.New(*userDetail.CreatedAt)
	}
	if userDetail.Confirmed != nil {
		result.Confirmed = *userDetail.Confirmed
	}
	if userDetail.Enabled != nil {
		result.Enabled = *userDetail.Enabled
	}
	if userDetail.Attributes != nil {
		for _, attribute := range *userDetail.Attributes {
			result.Attributes[common.PtrToString(attribute.Key)] = common.PtrToString(attribute.Value)
		}
	}
	return result
}
