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

type AttributeService interface {
	AddAttribute(ctx context.Context, data *openapi.AttributeData) (*openapi.AttributeDetail, error)
	DeleteAttribute(ctx context.Context, id openapi_types.UUID) error
	GetAttribute(ctx context.Context, id openapi_types.UUID) (*openapi.AttributeDetail, error)
	GetAttributes(ctx context.Context, criteria *SearchAttributeCriteria, pageable *common.Pageable) (*common.Page[openapi.AttributeDetail], error)
	SetAttribute(ctx context.Context, id openapi_types.UUID, data *openapi.AttributeData) (*openapi.AttributeDetail, error)
}

var _ AttributeService = (*attributeService)(nil)

type attributeService struct {
	attributeRepository repository.AttributeRepository
}

func NewAttributeService(attributeRepository repository.AttributeRepository) AttributeService {
	return &attributeService{attributeRepository}
}

func (as *attributeService) AddAttribute(ctx context.Context, data *openapi.AttributeData) (*openapi.AttributeDetail, error) {
	count, err := as.attributeRepository.CountByKey(ctx, data.Key)
	if err != nil {
		return nil, err
	}

	if count > 0 {
		return nil, common.NewServiceError(http.StatusConflict, string(openapi.INVALIDFIELD), "'key' already exists")
	}

	attribute, err := as.attributeRepository.AddAttribute(ctx, &repository.AttributeData{
		Key:      data.Key,
		Required: data.Required,
		Hidden:   data.Hidden,
	})
	if err != nil {
		return nil, err
	}

	return toAttributeDetail(attribute), nil
}

func (as *attributeService) DeleteAttribute(ctx context.Context, id openapi_types.UUID) error {
	count, err := as.attributeRepository.CountById(ctx, common.ToPgUUID(&id))
	if err != nil {
		return err
	}

	if count == 0 {
		return common.NewServiceError(http.StatusNotFound, string(openapi.NOTFOUND), "attribute does not exist")
	}

	return as.attributeRepository.DeleteAttributeById(ctx, common.ToPgUUID(&id))
}

func (as *attributeService) GetAttribute(ctx context.Context, id openapi_types.UUID) (*openapi.AttributeDetail, error) {
	attribute, err := as.attributeRepository.GetAttributeById(ctx, common.ToPgUUID(&id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.NewServiceError(http.StatusNotFound, string(openapi.NOTFOUND), "attribute not found")
	}
	if err != nil {
		return nil, err
	}

	return toAttributeDetail(attribute), nil
}

func (as *attributeService) GetAttributes(ctx context.Context, criteria *SearchAttributeCriteria, pageable *common.Pageable) (*common.Page[openapi.AttributeDetail], error) {
	page, err := as.attributeRepository.SearchAttributes(ctx, &repository.SearchAttributesCriteria{
		SearchField: criteria.SearchField,
	}, pageable)
	if err != nil {
		return nil, err
	}

	content := make([]openapi.AttributeDetail, len(page.Content))
	for i, attribute := range page.Content {
		content[i] = *toAttributeDetail(attribute)
	}

	return &common.Page[openapi.AttributeDetail]{
		Pageable:      pageable,
		TotalElements: page.TotalElements,
		TotalPages:    page.TotalPages,
		First:         page.First,
		Last:          page.Last,
		Content:       content,
		Empty:         page.Empty,
	}, nil
}

func (as *attributeService) SetAttribute(ctx context.Context, id openapi_types.UUID, data *openapi.AttributeData) (*openapi.AttributeDetail, error) {
	count, err := as.attributeRepository.CountById(ctx, common.ToPgUUID(&id))
	if err != nil {
		return nil, err
	}

	if count == 0 {
		return nil, common.NewServiceError(http.StatusNotFound, string(openapi.NOTFOUND), "attribute does not exist")
	}

	count, err = as.attributeRepository.CountByKeyAndNotId(ctx, data.Key, common.ToPgUUID(&id))
	if err != nil {
		return nil, err
	}

	if count > 0 {
		return nil, common.NewServiceError(http.StatusConflict, string(openapi.INVALIDFIELD), "'key' already exists")
	}

	attribute, err := as.attributeRepository.SetAttribute(ctx, common.ToPgUUID(&id), &repository.AttributeData{
		Key:      data.Key,
		Required: data.Required,
		Hidden:   data.Hidden,
	})
	if err != nil {
		return nil, err
	}

	return toAttributeDetail(attribute), nil
}

func toAttributeDetail(a *repository.Attribute) *openapi.AttributeDetail {
	return &openapi.AttributeDetail{
		Id:       common.FromPgUUID(a.ID),
		Key:      &a.Key,
		Required: &a.Required,
		Hidden:   &a.Hidden,
	}
}
