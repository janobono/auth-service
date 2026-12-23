package service

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/config"
	"github.com/janobono/auth-service/internal/repository"
	"github.com/janobono/auth-service/internal/security"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

const (
	jwkUseAccess  = "access"
	jwkUseRefresh = "refresh"
	jwkUseConfirm = "confirm"
)

// ErrKeyLookup marks a failure to read a key, as opposed to a token that names
// an unknown or unsuitable one.
var ErrKeyLookup = errors.New("key lookup failed")

type JwtService interface {
	GetAccessJwtToken(ctx context.Context) (*security.JwtToken, error)
	GetRefreshJwtToken(ctx context.Context) (*security.JwtToken, error)
	GetConfirmJwtToken(ctx context.Context) (*security.JwtToken, error)
	GetPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error)
	GenerateAuthToken(token *security.JwtToken, id openapi_types.UUID, authorities []string) (string, error)
	ParseAuthToken(ctx context.Context, jwtToken *security.JwtToken, token string) (*openapi_types.UUID, []string, error)
}

var _ JwtService = (*jwtService)(nil)

type jwtService struct {
	securityConfig *config.SecurityConfig
	jwkRepository  repository.JwkRepository

	mutex        sync.Mutex
	accessToken  *security.JwtToken
	refreshToken *security.JwtToken
	confirmToken *security.JwtToken
}

func NewJwtService(securityConfig *config.SecurityConfig, jwkRepository repository.JwkRepository) JwtService {
	return &jwtService{
		securityConfig: securityConfig,
		jwkRepository:  jwkRepository,
	}
}

func (js *jwtService) GetAccessJwtToken(ctx context.Context) (*security.JwtToken, error) {
	return js.getJwtToken(
		ctx,
		jwkUseAccess,
		js.securityConfig.AccessTokenExpiresIn,
		js.securityConfig.AccessTokenJwkExpiresIn,
		&js.accessToken,
	)
}

func (js *jwtService) GetRefreshJwtToken(ctx context.Context) (*security.JwtToken, error) {
	return js.getJwtToken(
		ctx,
		jwkUseRefresh,
		js.securityConfig.RefreshTokenExpiresIn,
		js.securityConfig.RefreshTokenJwkExpiresIn,
		&js.refreshToken,
	)
}

func (js *jwtService) GetConfirmJwtToken(ctx context.Context) (*security.JwtToken, error) {
	return js.getJwtToken(
		ctx,
		jwkUseConfirm,
		js.securityConfig.ContentTokenExpiresIn,
		js.securityConfig.ContentTokenJwkExpiresIn,
		&js.confirmToken,
	)
}

func (js *jwtService) getJwtToken(
	ctx context.Context,
	use string,
	tokenExpiration, jwkExpiration time.Duration,
	cached **security.JwtToken,
) (*security.JwtToken, error) {
	js.mutex.Lock()
	defer js.mutex.Unlock()

	now := time.Now().UTC()

	if *cached != nil && now.Before((*cached).KeyExpiration()) {
		return *cached, nil
	}

	jwk, err := js.jwkRepository.GetActiveJwk(ctx, use)

	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if errors.Is(err, pgx.ErrNoRows) || now.After(jwk.ExpiresAt) {
		jwk, err = js.jwkRepository.AddJwk(ctx, use, jwkExpiration, tokenExpiration)
		if err != nil {
			return nil, err
		}
	}

	token := security.NewJwtToken(
		jwt.SigningMethodRS256,
		jwk.PrivateKey,
		jwk.PublicKey,
		jwk.ID.String(),
		js.securityConfig.TokenIssuer,
		use,
		tokenExpiration,
		jwk.ExpiresAt,
		func(ctx context.Context, kid string) (*rsa.PublicKey, error) {
			return js.getPublicKeyForUse(ctx, kid, use)
		},
	)

	*cached = token
	return token, nil
}

func (js *jwtService) GetPublicKey(ctx context.Context, kid string) (*rsa.PublicKey, error) {
	id, err := common.StringToPgUUID(kid)
	if err != nil {
		return nil, err
	}

	jwk, err := js.jwkRepository.GetJwk(ctx, id)
	if err != nil {
		return nil, err
	}

	return jwk.PublicKey, nil
}

// getPublicKeyForUse resolves a key by kid and rejects keys issued for another use,
// so e.g. a refresh-key-signed token can't validate as an access token.
func (js *jwtService) getPublicKeyForUse(ctx context.Context, kid, use string) (*rsa.PublicKey, error) {
	id, err := common.StringToPgUUID(kid)
	if err != nil {
		return nil, err
	}

	jwk, err := js.jwkRepository.GetJwk(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("unknown key %s: %w", kid, err)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrKeyLookup, err)
	}

	if jwk.Use != use {
		return nil, fmt.Errorf("key %s has use %q, expected %q", kid, jwk.Use, use)
	}

	return jwk.PublicKey, nil
}

func (js *jwtService) GenerateAuthToken(token *security.JwtToken, id openapi_types.UUID, authorities []string) (string, error) {
	claims := jwt.MapClaims{
		"sub": id.String(),
		"aud": authorities,
	}
	return token.GenerateToken(claims)
}

func (js *jwtService) ParseAuthToken(ctx context.Context, jwtToken *security.JwtToken, token string) (*openapi_types.UUID, []string, error) {
	claims, err := jwtToken.ParseToken(ctx, token)
	if err != nil {
		return nil, nil, err
	}

	idString, ok := (claims)["sub"].(string)

	if !ok {
		return nil, nil, errors.New("token has no subject")
	}

	id, err := common.StringToOpenapiUUID(idString)
	if err != nil {
		return nil, nil, err
	}

	var authorities []string
	if aud, ok := (claims)["aud"].([]any); ok {
		for _, a := range aud {
			if aStr, ok := a.(string); ok {
				authorities = append(authorities, aStr)
			}
		}
	}

	return id, authorities, nil
}
