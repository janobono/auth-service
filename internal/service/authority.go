package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/repository"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

type AuthorityService interface {
	AddAuthority(ctx context.Context, data *openapi.AuthorityData) (*openapi.AuthorityDetail, error)
	DeleteAuthority(ctx context.Context, id openapi_types.UUID) error
	GetAuthority(ctx context.Context, id openapi_types.UUID) (*openapi.AuthorityDetail, error)
	GetAuthorities(ctx context.Context, criteria *SearchAuthorityCriteria, pageable *common.Pageable) (*common.Page[openapi.AuthorityDetail], error)
	SetAuthority(ctx context.Context, id openapi_types.UUID, data *openapi.AuthorityData) (*openapi.AuthorityDetail, error)
}

var _ AuthorityService = (*authorityService)(nil)

type authorityService struct {
	authorityRepository repository.AuthorityRepository
}

func NewAuthorityService(authorityRepository repository.AuthorityRepository) AuthorityService {
	return &authorityService{authorityRepository}
}

func (as *authorityService) AddAuthority(ctx context.Context, data *openapi.AuthorityData) (*openapi.AuthorityDetail, error) {
	count, err := as.authorityRepository.CountByAuthority(ctx, data.Authority)
	if err != nil {
		return nil, err
	}

	if count > 0 {
		return nil, common.NewServiceError(http.StatusConflict, string(openapi.INVALIDFIELD), "'authority' already exists")
	}

	authority, err := as.authorityRepository.AddAuthority(ctx, &repository.AuthorityData{
		Authority: data.Authority,
	})
	if err != nil {
		return nil, err
	}

	return toAuthorityDetail(authority), nil
}

func (as *authorityService) DeleteAuthority(ctx context.Context, id openapi_types.UUID) error {
	count, err := as.authorityRepository.CountById(ctx, common.ToPgUUID(&id))
	if err != nil {
		return err
	}

	if count == 0 {
		return common.NewServiceError(http.StatusNotFound, string(openapi.NOTFOUND), "authority does not exist")
	}

	return as.authorityRepository.DeleteAuthorityById(ctx, common.ToPgUUID(&id))
}

func (as *authorityService) GetAuthority(ctx context.Context, id openapi_types.UUID) (*openapi.AuthorityDetail, error) {
	authority, err := as.authorityRepository.GetAuthorityById(ctx, common.ToPgUUID(&id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.NewServiceError(http.StatusNotFound, string(openapi.NOTFOUND), "authority not found")
	}
	if err != nil {
		return nil, err
	}

	return toAuthorityDetail(authority), nil
}

func (as *authorityService) GetAuthorities(ctx context.Context, criteria *SearchAuthorityCriteria, pageable *common.Pageable) (*common.Page[openapi.AuthorityDetail], error) {
	page, err := as.authorityRepository.SearchAuthorities(ctx, &repository.SearchAuthoritiesCriteria{
		SearchField: criteria.SearchField,
	}, pageable)
	if err != nil {
		return nil, err
	}

	content := make([]openapi.AuthorityDetail, len(page.Content))
	for i, authority := range page.Content {
		content[i] = *toAuthorityDetail(authority)
	}

	return &common.Page[openapi.AuthorityDetail]{
		Pageable:      pageable,
		TotalElements: page.TotalElements,
		TotalPages:    page.TotalPages,
		First:         page.First,
		Last:          page.Last,
		Content:       content,
		Empty:         page.Empty,
	}, nil
}

func (as *authorityService) SetAuthority(ctx context.Context, id openapi_types.UUID, data *openapi.AuthorityData) (*openapi.AuthorityDetail, error) {
	count, err := as.authorityRepository.CountById(ctx, common.ToPgUUID(&id))
	if err != nil {
		return nil, err
	}

	if count == 0 {
		return nil, common.NewServiceError(http.StatusNotFound, string(openapi.NOTFOUND), "authority does not exist")
	}

	count, err = as.authorityRepository.CountByAuthorityAndNotId(ctx, data.Authority, common.ToPgUUID(&id))
	if err != nil {
		return nil, err
	}

	if count > 0 {
		return nil, common.NewServiceError(http.StatusConflict, string(openapi.INVALIDFIELD), "'authority' already exists")
	}

	authority, err := as.authorityRepository.SetAuthority(ctx, common.ToPgUUID(&id), &repository.AuthorityData{
		Authority: data.Authority,
	})
	if err != nil {
		return nil, err
	}

	return toAuthorityDetail(authority), nil
}

func toAuthorityDetail(a *repository.Authority) *openapi.AuthorityDetail {
	return &openapi.AuthorityDetail{
		Id:        common.FromPgUUID(a.ID),
		Authority: &a.Authority,
	}
}
