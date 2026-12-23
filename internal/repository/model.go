package repository

import (
	"crypto/rsa"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/janobono/auth-service/generated/sqlc"
)

type Attribute struct {
	ID       pgtype.UUID
	Key      string
	Required bool
	Hidden   bool
}

type AttributeData struct {
	Key      string
	Required bool
	Hidden   bool
}

type Authority struct {
	ID        pgtype.UUID
	Authority string
}

type AuthorityData struct {
	Authority string
}

type Jwk struct {
	ID         pgtype.UUID
	Kty        string
	Use        string
	Alg        string
	PublicKey  *rsa.PublicKey
	PrivateKey *rsa.PrivateKey
	Active     bool
	CreatedAt  time.Time
	ExpiresAt  time.Time
}

type SearchAttributesCriteria struct {
	SearchField string
}

type SearchAuthoritiesCriteria struct {
	SearchField string
}

type SearchUsersCriteria struct {
	SearchField   string
	Email         string
	AttributeKeys []string
}

type User struct {
	ID        pgtype.UUID
	CreatedAt time.Time
	Email     string
	Password  string
	Confirmed bool
	Enabled   bool
}

type UserAttributesData struct {
	UserID     pgtype.UUID
	Attributes []*UserAttribute
}

type UserAuthoritiesData struct {
	UserID      pgtype.UUID
	Authorities []*Authority
}

type UserData struct {
	Email     string
	Password  string
	Confirmed bool
	Enabled   bool
}

type UserAttribute struct {
	Attribute *Attribute
	Value     string
}

func toAttribute(attribute *sqlc.Attribute) *Attribute {
	return &Attribute{
		ID:       attribute.ID,
		Key:      attribute.Key,
		Required: attribute.Required,
		Hidden:   attribute.Hidden,
	}
}

func toAuthority(authority *sqlc.Authority) *Authority {
	return &Authority{
		ID:        authority.ID,
		Authority: authority.Authority,
	}
}

func toUser(user *sqlc.User) *User {
	return &User{
		ID:        user.ID,
		CreatedAt: user.CreatedAt.Time,
		Email:     user.Email,
		Password:  user.Password,
		Confirmed: user.Confirmed,
		Enabled:   user.Enabled,
	}
}

func toUserAttribute(attribute *sqlc.GetUserAttributesRow) *UserAttribute {
	return &UserAttribute{
		Attribute: &Attribute{
			ID:       attribute.ID,
			Key:      attribute.Key,
			Required: attribute.Required,
			Hidden:   attribute.Hidden,
		},
		Value: func() string {
			if attribute.Value.Valid {
				return attribute.Value.String
			}
			return ""
		}(),
	}
}
