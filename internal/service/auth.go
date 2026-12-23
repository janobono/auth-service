package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/client"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/config"
	"github.com/janobono/auth-service/internal/repository"
	"github.com/janobono/auth-service/internal/security"
	openapi_types "github.com/oapi-codegen/runtime/types"
)

// Claims of confirmation tokens.
const (
	confirmationTypeKey = "CONFIRMATION_TYPE"
	idKey               = "ID"
	passwordKey         = "PASSWORD"

	confirmUserType   = "CONFIRM_USER"
	resetPasswordType = "RESET_PASSWORD"
)

type AuthService interface {
	ChangeEmail(ctx context.Context, userDetail *openapi.UserDetail, data *openapi.ChangeEmail) (*openapi.AuthenticationResponse, error)
	ChangePassword(ctx context.Context, userDetail *openapi.UserDetail, data *openapi.ChangePassword) (*openapi.AuthenticationResponse, error)
	ChangeUserAttributes(ctx context.Context, userDetail *openapi.UserDetail, data *openapi.ChangeUserAttributes) (*openapi.AuthenticationResponse, error)
	Confirm(ctx context.Context, data *openapi.Confirmation) (*openapi.AuthenticationResponse, error)
	RefreshToken(ctx context.Context, refreshToken string) (*openapi.AuthenticationResponse, error)
	ResendConfirmation(ctx context.Context, data *openapi.ResendConfirmation) error
	ResetPassword(ctx context.Context, data *openapi.ResetPassword) error
	SignIn(ctx context.Context, data *openapi.SignIn) (*openapi.AuthenticationResponse, error)
	SignUp(ctx context.Context, data *openapi.SignUp) (*openapi.AuthenticationResponse, error)
}

var _ AuthService = (*authService)(nil)

type authService struct {
	appConfig           *config.AppConfig
	mailConfig          *config.MailConfig
	passwordEncoder     *security.PasswordEncoder
	randomString        *security.RandomString
	captchaClient       client.CaptchaClient
	mailClient          client.MailClient
	jwtService          JwtService
	attributeRepository repository.AttributeRepository
	authorityRepository repository.AuthorityRepository
	userRepository      repository.UserRepository
}

func NewAuthService(
	appConfig *config.AppConfig,
	mailConfig *config.MailConfig,
	passwordEncoder *security.PasswordEncoder,
	randomString *security.RandomString,
	captchaClient client.CaptchaClient,
	mailClient client.MailClient,
	jwtService JwtService,
	attributeRepository repository.AttributeRepository,
	authorityRepository repository.AuthorityRepository,
	userRepository repository.UserRepository,
) AuthService {
	return &authService{
		appConfig:           appConfig,
		mailConfig:          mailConfig,
		passwordEncoder:     passwordEncoder,
		randomString:        randomString,
		captchaClient:       captchaClient,
		mailClient:          mailClient,
		jwtService:          jwtService,
		attributeRepository: attributeRepository,
		authorityRepository: authorityRepository,
		userRepository:      userRepository,
	}
}

func (as *authService) ChangeEmail(ctx context.Context, userDetail *openapi.UserDetail, data *openapi.ChangeEmail) (*openapi.AuthenticationResponse, error) {
	if err := as.captchaClient.Validate(ctx, data.CaptchaText, data.CaptchaToken); err != nil {
		return nil, err
	}

	user, err := as.getUser(ctx, userDetail.Id)
	if err != nil {
		return nil, err
	}

	email := common.ToScDf(string(data.Email))

	count, err := as.userRepository.CountByEmailAndNotId(ctx, email, user.ID)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, common.NewServiceError(http.StatusBadRequest, string(openapi.EMAILALREADYEXISTS), "'email' already exists")
	}

	if err := as.checkPassword(user, data.Password); err != nil {
		return nil, err
	}

	user, err = as.userRepository.SetUserEmail(ctx, user.ID, email)
	if err != nil {
		return nil, err
	}

	authorities, err := as.getAuthorities(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	return as.createAuthenticationResponse(ctx, user.ID, authorities)
}

func (as *authService) ChangePassword(ctx context.Context, userDetail *openapi.UserDetail, data *openapi.ChangePassword) (*openapi.AuthenticationResponse, error) {
	if err := as.captchaClient.Validate(ctx, data.CaptchaText, data.CaptchaToken); err != nil {
		return nil, err
	}

	user, err := as.getUser(ctx, userDetail.Id)
	if err != nil {
		return nil, err
	}

	if err := as.checkPassword(user, data.OldPassword); err != nil {
		return nil, err
	}

	password, err := as.passwordEncoder.Encode(data.NewPassword)
	if err != nil {
		return nil, err
	}

	user, err = as.userRepository.SetUserPassword(ctx, user.ID, password)
	if err != nil {
		return nil, err
	}

	authorities, err := as.getAuthorities(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	return as.createAuthenticationResponse(ctx, user.ID, authorities)
}

func (as *authService) ChangeUserAttributes(
	ctx context.Context,
	userDetail *openapi.UserDetail,
	data *openapi.ChangeUserAttributes,
) (*openapi.AuthenticationResponse, error) {
	if err := as.captchaClient.Validate(ctx, data.CaptchaText, data.CaptchaToken); err != nil {
		return nil, err
	}

	user, err := as.getUser(ctx, userDetail.Id)
	if err != nil {
		return nil, err
	}

	savedAttributes, err := as.userRepository.GetUserAttributes(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	mandatoryAttributes := make(map[string]string, len(savedAttributes))
	for _, savedAttribute := range savedAttributes {
		mandatoryAttributes[savedAttribute.Attribute.Key] = savedAttribute.Value
	}

	userAttributes, err := as.createAttributes(ctx, data.Attributes, mandatoryAttributes)
	if err != nil {
		return nil, err
	}

	if _, err = as.userRepository.SetUserAttributes(ctx, &repository.UserAttributesData{
		UserID:     user.ID,
		Attributes: userAttributes,
	}); err != nil {
		return nil, err
	}

	authorities, err := as.getAuthorities(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	return as.createAuthenticationResponse(ctx, user.ID, authorities)
}

func (as *authService) Confirm(ctx context.Context, data *openapi.Confirmation) (*openapi.AuthenticationResponse, error) {
	confirmationData, err := as.parseConfirmationToken(ctx, data.Token)
	if err != nil {
		return nil, err
	}

	confirmationType, ok := confirmationData[confirmationTypeKey]
	if !ok {
		return nil, common.NewServiceError(http.StatusBadRequest, string(openapi.INVALIDFIELD), "confirmation type not found")
	}

	var (
		user *repository.User
	)

	switch confirmationType {
	case confirmUserType:
		user, err = as.confirmUser(ctx, confirmationData)
	case resetPasswordType:
		user, err = as.resetPassword(ctx, confirmationData)
	default:
		return nil, common.NewServiceError(http.StatusBadRequest, string(openapi.INVALIDFIELD), "unsupported confirmation type")
	}
	if err != nil {
		return nil, err
	}

	authorities, err := as.getAuthorities(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	return as.createAuthenticationResponse(ctx, user.ID, authorities)
}

func (as *authService) RefreshToken(ctx context.Context, refreshToken string) (*openapi.AuthenticationResponse, error) {
	refreshJwt, err := as.jwtService.GetRefreshJwtToken(ctx)
	if err != nil {
		return nil, err
	}

	id, _, err := as.jwtService.ParseAuthToken(ctx, refreshJwt, refreshToken)
	if errors.Is(err, ErrKeyLookup) {
		return nil, err
	}
	if err != nil {
		slog.Warn("Invalid refresh token", "error", err)
		return nil, invalidTokenError()
	}

	// The user may have been disabled or got other authorities since the sign-in.
	user, err := as.getUser(ctx, id)
	if err != nil {
		return nil, err
	}

	authorities, err := as.getAuthorities(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	accessToken, err := as.createAccessToken(ctx, user.ID, authorities)
	if err != nil {
		return nil, err
	}

	return &openapi.AuthenticationResponse{
		AccessToken:  &accessToken,
		RefreshToken: &refreshToken,
	}, nil
}

func (as *authService) ResendConfirmation(ctx context.Context, data *openapi.ResendConfirmation) error {
	if err := as.captchaClient.Validate(ctx, data.CaptchaText, data.CaptchaToken); err != nil {
		return err
	}

	user, err := as.getUserByEmail(ctx, data.Email)
	if err != nil {
		return err
	}

	return as.sendConfirmationMail(ctx, user)
}

func (as *authService) ResetPassword(ctx context.Context, data *openapi.ResetPassword) error {
	if err := as.captchaClient.Validate(ctx, data.CaptchaText, data.CaptchaToken); err != nil {
		return err
	}

	user, err := as.getUserByEmail(ctx, data.Email)
	if err != nil {
		return err
	}

	return as.sendResetPasswordMail(ctx, user)
}

func (as *authService) SignIn(ctx context.Context, data *openapi.SignIn) (*openapi.AuthenticationResponse, error) {
	user, err := as.getUserByEmail(ctx, data.Email)
	if err != nil {
		return nil, err
	}

	if err := as.checkPassword(user, data.Password); err != nil {
		return nil, err
	}

	authorities, err := as.getAuthorities(ctx, user.ID)
	if err != nil {
		return nil, err
	}

	return as.createAuthenticationResponse(ctx, user.ID, authorities)
}

func (as *authService) SignUp(ctx context.Context, data *openapi.SignUp) (*openapi.AuthenticationResponse, error) {
	if err := as.captchaClient.Validate(ctx, data.CaptchaText, data.CaptchaToken); err != nil {
		return nil, err
	}

	email := common.ToScDf(string(data.Email))
	password, err := as.passwordEncoder.Encode(data.Password)
	if err != nil {
		return nil, err
	}

	count, err := as.userRepository.CountByEmail(ctx, email)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, common.NewServiceError(http.StatusBadRequest, string(openapi.EMAILALREADYEXISTS), "'email' already exists")
	}

	userAttributes, err := as.createAttributes(ctx, data.Attributes, as.appConfig.MandatoryUserAttributes)
	if err != nil {
		return nil, err
	}

	userAuthorities, err := as.createAuthorities(ctx, as.appConfig.MandatoryUserAuthorities)
	if err != nil {
		return nil, err
	}

	user, err := as.userRepository.AddUserWithAttributesAndAuthorities(ctx, &repository.UserData{
		Email:     email,
		Password:  password,
		Confirmed: false,
		Enabled:   true,
	}, userAttributes, userAuthorities)
	if err != nil {
		return nil, err
	}

	authorities := make([]string, len(userAuthorities))
	for i, saAuthority := range userAuthorities {
		authorities[i] = saAuthority.Authority
	}

	// The account exists now, so a lost mail must not fail the sign-up: a retry would
	// only get "email already exists". The mail can be requested again.
	if err := as.sendConfirmationMail(context.WithoutCancel(ctx), user); err != nil {
		slog.Error("Failed to send confirmation mail", "user_id", user.ID.String(), "error", err)
	}

	return as.createAuthenticationResponse(ctx, user.ID, authorities)
}

func (as *authService) checkEnabled(user *repository.User) error {
	if !user.Enabled {
		return common.NewServiceError(http.StatusForbidden, string(openapi.USERNOTENABLED), "account not enabled")
	}
	return nil
}

func (as *authService) checkPassword(user *repository.User, password string) error {
	if err := as.passwordEncoder.Compare(password, user.Password); err != nil {
		return common.NewServiceError(http.StatusForbidden, string(openapi.INVALIDCREDENTIALS), "wrong password")
	}
	return nil
}

func (as *authService) createAccessToken(ctx context.Context, id pgtype.UUID, authorities []string) (string, error) {
	accessJwt, err := as.jwtService.GetAccessJwtToken(ctx)
	if err != nil {
		return "", err
	}

	return as.jwtService.GenerateAuthToken(accessJwt, *common.FromPgUUID(id), authorities)
}

func (as *authService) createAuthenticationResponse(ctx context.Context, id pgtype.UUID, authorities []string) (*openapi.AuthenticationResponse, error) {
	accessToken, err := as.createAccessToken(ctx, id, authorities)
	if err != nil {
		return nil, err
	}

	refreshJwt, err := as.jwtService.GetRefreshJwtToken(ctx)
	if err != nil {
		return nil, err
	}

	refreshToken, err := as.jwtService.GenerateAuthToken(refreshJwt, *common.FromPgUUID(id), authorities)
	if err != nil {
		return nil, err
	}

	return &openapi.AuthenticationResponse{
		AccessToken:  &accessToken,
		RefreshToken: &refreshToken,
	}, nil
}

func (as *authService) createAttributes(
	ctx context.Context,
	attributes []openapi.AttributeValueData,
	mandatoryAttributes map[string]string,
) ([]*repository.UserAttribute, error) {

	userAttributeMap := make(map[string]string, len(attributes))
	for _, attribute := range attributes {
		userAttributeMap[attribute.Key] = attribute.Value
	}

	userAttributes := make([]*repository.UserAttribute, 0, len(userAttributeMap)+len(mandatoryAttributes))

	allAttributesMap, err := as.getAllAttributesMap(ctx)
	if err != nil {
		return nil, err
	}

	for k, v := range userAttributeMap {
		attr, ok := allAttributesMap[k]
		if !ok {
			return nil, common.NewServiceError(
				http.StatusBadRequest, string(openapi.INVALIDFIELD),
				fmt.Sprintf("unknown attribute key '%s'", k),
			)
		}
		if attr.Hidden {
			return nil, common.NewServiceError(
				http.StatusBadRequest, string(openapi.INVALIDFIELD),
				fmt.Sprintf("attribute '%s' is not settable", k),
			)
		}
		if strings.TrimSpace(v) == "" {
			return nil, common.NewServiceError(
				http.StatusBadRequest, string(openapi.INVALIDFIELD),
				fmt.Sprintf("attribute '%s' value must not be blank", k),
			)
		}
		userAttributes = append(userAttributes, &repository.UserAttribute{Attribute: attr, Value: v})
	}

	for k, v := range mandatoryAttributes {
		attr, ok := allAttributesMap[k]
		if !ok {
			return nil, common.NewServiceError(
				http.StatusInternalServerError, string(openapi.INVALIDFIELD),
				fmt.Sprintf("mandatory attribute '%s' is not defined", k),
			)
		}
		if _, has := userAttributeMap[k]; !has {
			if strings.TrimSpace(v) == "" {
				return nil, common.NewServiceError(
					http.StatusBadRequest, string(openapi.INVALIDFIELD),
					fmt.Sprintf("mandatory attribute '%s' value must not be blank", k),
				)
			}
			userAttributes = append(userAttributes, &repository.UserAttribute{Attribute: attr, Value: v})
		}
	}

	for k, attr := range allAttributesMap {
		if attr.Required && !attr.Hidden {
			if _, inUser := userAttributeMap[k]; !inUser {
				if _, inMandatory := mandatoryAttributes[k]; !inMandatory {
					return nil, common.NewServiceError(
						http.StatusBadRequest, string(openapi.REQUIREDATTRIBUTE),
						fmt.Sprintf("attribute '%s' is required", k),
					)
				}
			}
		}
	}

	return userAttributes, nil
}

func (as *authService) createAuthorities(
	ctx context.Context,
	mandatoryAuthorities []string,
) ([]*repository.Authority, error) {
	allAuthoritiesMap, err := as.getAllAuthoritiesMap(ctx)
	if err != nil {
		return nil, err
	}

	userAuthorities := make([]*repository.Authority, 0, len(mandatoryAuthorities))

	for _, k := range mandatoryAuthorities {
		if strings.TrimSpace(k) == "" {
			return nil, common.NewServiceError(
				http.StatusBadRequest, string(openapi.INVALIDFIELD),
				"mandatory authority must not be blank",
			)
		}

		authority, ok := allAuthoritiesMap[k]
		if !ok {
			return nil, common.NewServiceError(
				http.StatusInternalServerError, string(openapi.INVALIDFIELD),
				fmt.Sprintf("mandatory authority '%s' is not defined", k),
			)
		}
		userAuthorities = append(userAuthorities, authority)
	}

	return userAuthorities, nil
}

func (as *authService) getAllAttributesMap(ctx context.Context) (map[string]*repository.Attribute, error) {
	allAttributes, err := as.attributeRepository.GetAllAttributes(ctx)
	if err != nil {
		return nil, err
	}

	allAttributesMap := make(map[string]*repository.Attribute, len(allAttributes))
	for _, attribute := range allAttributes {
		allAttributesMap[attribute.Key] = attribute
	}

	return allAttributesMap, nil
}

func (as *authService) getAllAuthoritiesMap(ctx context.Context) (map[string]*repository.Authority, error) {
	allAuthorities, err := as.authorityRepository.GetAllAuthorities(ctx)
	if err != nil {
		return nil, err
	}

	allAuthoritiesMap := make(map[string]*repository.Authority, len(allAuthorities))
	for _, authority := range allAuthorities {
		allAuthoritiesMap[authority.Authority] = authority
	}

	return allAuthoritiesMap, nil
}

func (as *authService) getAuthorities(ctx context.Context, id pgtype.UUID) ([]string, error) {
	userAuthorities, err := as.userRepository.GetUserAuthorities(ctx, id)
	if err != nil {
		return nil, err
	}

	authorities := make([]string, len(userAuthorities))
	for i, saAuthority := range userAuthorities {
		authorities[i] = saAuthority.Authority
	}
	return authorities, nil
}

// getUser returns an enabled user.
func (as *authService) getUser(ctx context.Context, id *openapi_types.UUID) (*repository.User, error) {
	user, err := as.userRepository.GetUserById(ctx, common.ToPgUUID(id))
	return as.checkUser(user, err)
}

// getUserByEmail returns an enabled user.
func (as *authService) getUserByEmail(ctx context.Context, email openapi_types.Email) (*repository.User, error) {
	user, err := as.userRepository.GetUserByEmail(ctx, common.ToScDf(string(email)))
	return as.checkUser(user, err)
}

func (as *authService) checkUser(user *repository.User, err error) (*repository.User, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, common.NewServiceError(http.StatusNotFound, string(openapi.NOTFOUND), "user not found")
	}
	if err != nil {
		return nil, err
	}

	if err := as.checkEnabled(user); err != nil {
		return nil, err
	}

	return user, nil
}

func (as *authService) generateConfirmationToken(ctx context.Context, data map[string]string) (string, error) {
	jwtToken, err := as.jwtService.GetConfirmJwtToken(ctx)
	if err != nil {
		return "", err
	}

	claims := make(jwt.MapClaims, len(data))
	for k, v := range data {
		claims[k] = v
	}

	return jwtToken.GenerateToken(claims)
}

func (as *authService) parseConfirmationToken(ctx context.Context, token string) (map[string]string, error) {
	jwtToken, err := as.jwtService.GetConfirmJwtToken(ctx)
	if err != nil {
		return nil, err
	}

	claims, err := jwtToken.ParseToken(ctx, token)
	if errors.Is(err, ErrKeyLookup) {
		return nil, err
	}
	if err != nil {
		slog.Warn("Invalid confirmation token", "error", err)
		return nil, invalidTokenError()
	}

	// Registered claims such as exp are numbers.
	result := make(map[string]string, len(claims))
	for k, v := range claims {
		if value, ok := v.(string); ok {
			result[k] = value
		}
	}

	return result, nil
}

func (as *authService) getConfirmationUser(ctx context.Context, data map[string]string) (*repository.User, error) {
	id, err := common.StringToOpenapiUUID(data[idKey])
	if err != nil {
		return nil, invalidTokenError()
	}

	return as.getUser(ctx, id)
}

func (as *authService) confirmUser(ctx context.Context, data map[string]string) (*repository.User, error) {
	user, err := as.getConfirmationUser(ctx, data)
	if err != nil {
		return nil, err
	}

	return as.userRepository.SetUserConfirmed(ctx, user.ID, true)
}

func (as *authService) resetPassword(ctx context.Context, data map[string]string) (*repository.User, error) {
	password, ok := data[passwordKey]
	if !ok {
		return nil, invalidTokenError()
	}

	user, err := as.getConfirmationUser(ctx, data)
	if err != nil {
		return nil, err
	}

	return as.userRepository.SetUserPassword(ctx, user.ID, password)
}

func (as *authService) confirmationURL(token string) string {
	return as.appConfig.ConfirmationWebUrl + as.appConfig.ConfirmationPath + url.QueryEscape(token)
}

func (as *authService) sendConfirmationMail(ctx context.Context, user *repository.User) error {
	if !as.appConfig.SignUpConfirmationMailEnabled {
		return nil
	}

	token, err := as.generateConfirmationToken(ctx, map[string]string{
		confirmationTypeKey: confirmUserType,
		idKey:               user.ID.String(),
	})
	if err != nil {
		return err
	}

	return as.mailClient.SendEmail(ctx, client.SignUpTemplate, &client.MailData{
		From:       as.mailConfig.User,
		Recipients: []string{user.Email},
		Subject:    as.mailConfig.SignUpMailSubject,
		Variables: map[string]string{
			"ConfirmationUrl": as.confirmationURL(token),
		},
	})
}

func (as *authService) sendResetPasswordMail(ctx context.Context, user *repository.User) error {
	newPassword, err := as.randomString.Generate()
	if err != nil {
		return err
	}

	// The token is signed but readable, so it carries only the hash, which is
	// stored as it is once the token is confirmed.
	encodedPassword, err := as.passwordEncoder.Encode(newPassword)
	if err != nil {
		return err
	}

	token, err := as.generateConfirmationToken(ctx, map[string]string{
		confirmationTypeKey: resetPasswordType,
		idKey:               user.ID.String(),
		passwordKey:         encodedPassword,
	})
	if err != nil {
		return err
	}

	return as.mailClient.SendEmail(ctx, client.ResetPasswordTemplate, &client.MailData{
		From:       as.mailConfig.User,
		Recipients: []string{user.Email},
		Subject:    as.mailConfig.ResetPasswordMailSubject,
		Variables: map[string]string{
			"NewPassword":     newPassword,
			"ConfirmationUrl": as.confirmationURL(token),
		},
	})
}

func invalidTokenError() error {
	return common.NewServiceError(http.StatusBadRequest, string(openapi.INVALIDTOKEN), "invalid token")
}
