package service

import (
	"context"
	"encoding/base64"
	"math/big"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/repository"
)

type JwkService interface {
	GetJwks(ctx context.Context) (*openapi.JWKS, error)
}

var _ JwkService = (*jwkService)(nil)

type jwkService struct {
	jwkRepository repository.JwkRepository
}

func NewJwkService(jwkRepository repository.JwkRepository) JwkService {
	return &jwkService{jwkRepository}
}

func (js *jwkService) GetJwks(ctx context.Context) (*openapi.JWKS, error) {
	activeJwks, err := js.jwkRepository.GetActiveJwks(ctx)
	if err != nil {
		return nil, err
	}

	keys := make([]openapi.JWK, len(activeJwks))

	for i, jwk := range activeJwks {
		n := base64.RawURLEncoding.EncodeToString(jwk.PublicKey.N.Bytes())

		e := base64.RawURLEncoding.EncodeToString(big.NewInt(int64(jwk.PublicKey.E)).Bytes())

		keys[i] = openapi.JWK{
			Kty: jwk.Kty,
			Kid: jwk.ID.String(),
			Use: jwk.Use,
			Alg: jwk.Alg,
			N:   n,
			E:   e,
		}
	}

	return &openapi.JWKS{Keys: &keys}, nil
}
