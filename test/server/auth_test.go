package server_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/config"
	"github.com/janobono/auth-service/internal/db"
	"github.com/janobono/auth-service/internal/repository"
	"github.com/janobono/auth-service/internal/server"
	tst "github.com/janobono/auth-service/test"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	userEmail    = "new@auth.org"
	userPassword = "password"
)

// authFixture is the HTTP interface with stubbed captcha and mail clients.
type authFixture struct {
	api
	mail           *tst.TstMailClient
	userRepository repository.UserRepository
}

func newAuthFixture(t *testing.T) *authFixture {
	t.Helper()
	tst.ResetDB(t, testDbCfg)
	setEnv(t, "127.0.0.1:0", "127.0.0.1:0")

	dataSource := db.NewDataSource(testDbCfg)
	t.Cleanup(dataSource.Close)

	_, err := repository.NewAuthorityRepository(dataSource).AddAuthority(t.Context(), &repository.AuthorityData{Authority: "customer"})
	require.NoError(t, err)
	attributes := repository.NewAttributeRepository(dataSource)
	for _, attribute := range []repository.AttributeData{{Key: "name", Required: true}, {Key: "note", Hidden: true}} {
		_, err := attributes.AddAttribute(t.Context(), &attribute)
		require.NoError(t, err)
	}

	mail := &tst.TstMailClient{}
	dependencies := server.NewDependencies(config.InitConfig(), dataSource, &tst.TstCaptchaClient{}, mail)
	httpServer := httptest.NewServer(server.NewRouter(dependencies))
	t.Cleanup(httpServer.Close)

	return &authFixture{
		api:            api{baseURL: httpServer.URL + "/api"},
		mail:           mail,
		userRepository: repository.NewUserRepository(dataSource),
	}
}

func signUpData(email string) openapi.SignUp {
	return openapi.SignUp{
		Email:        openapi_types.Email(email),
		Password:     userPassword,
		Attributes:   []openapi.AttributeValueData{{Key: "name", Value: "New User"}},
		CaptchaText:  tst.CaptchaText,
		CaptchaToken: "token",
	}
}

func (f *authFixture) signUp(t *testing.T) string {
	t.Helper()
	var result openapi.AuthenticationResponse
	f.call(t, http.MethodPost, "/auth/sign-up", "", signUpData(userEmail), http.StatusCreated, &result)
	return *result.AccessToken
}

func (f *authFixture) userDetail(t *testing.T, token string) openapi.UserDetail {
	t.Helper()
	var result openapi.UserDetail
	f.call(t, http.MethodGet, "/auth/user-detail", token, nil, http.StatusOK, &result)
	return result
}

// mailToken returns the token from the confirmation link in the last mail.
func (f *authFixture) mailToken(t *testing.T) string {
	t.Helper()
	link, err := url.Parse(f.mail.LastEmail().Variables["ConfirmationUrl"])
	require.NoError(t, err)
	token := link.Query().Get("token")
	require.NotEmpty(t, token)
	return token
}

func TestSignUpAndConfirm(t *testing.T) {
	f := newAuthFixture(t)

	token := f.signUp(t)
	detail := f.userDetail(t, token)
	assert.Equal(t, userEmail, string(*detail.Email))
	assert.False(t, *detail.Confirmed)
	require.Len(t, *detail.Authorities, 1)
	assert.Equal(t, "customer", *(*detail.Authorities)[0].Authority)
	require.Len(t, *detail.Attributes, 1)
	assert.Equal(t, "New User", *(*detail.Attributes)[0].Value)

	mail := f.mail.LastEmail()
	assert.Equal(t, []string{userEmail}, mail.Recipients)
	assert.Equal(t, "no-reply@auth.org", mail.From)
	assert.Equal(t, "Sign up", mail.Subject)

	var confirmed openapi.AuthenticationResponse
	f.call(t, http.MethodPost, "/auth/confirm", "", openapi.Confirmation{Token: f.mailToken(t)}, http.StatusOK, &confirmed)
	assert.True(t, *f.userDetail(t, *confirmed.AccessToken).Confirmed)

	// Only confirmation tokens confirm.
	for _, wrong := range []string{"not-a-token", token} {
		f.fail(t, http.MethodPost, "/auth/confirm", "", openapi.Confirmation{Token: wrong}, http.StatusBadRequest, openapi.INVALIDTOKEN)
	}
	// And they don't sign anybody in.
	f.fail(t, http.MethodGet, "/auth/user-detail", f.mailToken(t), nil, http.StatusUnauthorized, openapi.UNAUTHORIZED)
}

func TestSignUp_Rejects(t *testing.T) {
	f := newAuthFixture(t)
	f.signUp(t)

	for name, tt := range map[string]struct {
		change func(data *openapi.SignUp)
		code   openapi.ErrorCode
	}{
		"wrong captcha":     {func(d *openapi.SignUp) { d.CaptchaText = "wrong" }, openapi.INVALIDCAPTCHA},
		"blank captcha":     {func(d *openapi.SignUp) { d.CaptchaText = " " }, openapi.INVALIDFIELD},
		"blank password":    {func(d *openapi.SignUp) { d.Password = " " }, openapi.INVALIDFIELD},
		"used email":        {func(d *openapi.SignUp) { d.Email = "NEW@auth.org" }, openapi.EMAILALREADYEXISTS},
		"missing attribute": {func(d *openapi.SignUp) { d.Attributes = []openapi.AttributeValueData{} }, openapi.REQUIREDATTRIBUTE},
		"unknown attribute": {func(d *openapi.SignUp) { d.Attributes[0].Key = "unknown" }, openapi.INVALIDFIELD},
		"hidden attribute":  {func(d *openapi.SignUp) { d.Attributes[0].Key = "note" }, openapi.INVALIDFIELD},
		"blank attribute":   {func(d *openapi.SignUp) { d.Attributes[0].Value = " " }, openapi.INVALIDFIELD},
	} {
		t.Run(name, func(t *testing.T) {
			data := signUpData("other@auth.org")
			tt.change(&data)
			f.fail(t, http.MethodPost, "/auth/sign-up", "", data, http.StatusBadRequest, tt.code)
		})
	}
	assert.Equal(t, 1, f.mail.SendCount())
}

func TestSignUp_SurvivesMailFailure(t *testing.T) {
	f := newAuthFixture(t)
	f.mail.SetError(common.NewServiceError(http.StatusBadGateway, string(openapi.UNKNOWN), "email delivery failed"))

	token := f.signUp(t)

	resend := openapi.ResendConfirmation{Email: userEmail, CaptchaText: tst.CaptchaText, CaptchaToken: "token"}
	f.fail(t, http.MethodPost, "/auth/resend-confirmation", "", resend, http.StatusBadGateway, openapi.UNKNOWN)

	f.mail.Reset()
	f.call(t, http.MethodPost, "/auth/resend-confirmation", "", resend, http.StatusOK, nil)
	f.call(t, http.MethodPost, "/auth/confirm", "", openapi.Confirmation{Token: f.mailToken(t)}, http.StatusOK, nil)
	assert.True(t, *f.userDetail(t, token).Confirmed)

	resend.Email = "unknown@auth.org"
	f.fail(t, http.MethodPost, "/auth/resend-confirmation", "", resend, http.StatusNotFound, openapi.NOTFOUND)
}

func TestResetPassword(t *testing.T) {
	f := newAuthFixture(t)
	f.signUp(t)

	f.call(t, http.MethodPost, "/auth/reset-password", "", openapi.ResetPassword{
		Email: userEmail, CaptchaText: tst.CaptchaText, CaptchaToken: "token",
	}, http.StatusOK, nil)
	newPassword := f.mail.LastEmail().Variables["NewPassword"]
	require.Len(t, newPassword, 8)

	// Nothing changes until the link is opened.
	f.signIn(t, userEmail, userPassword)

	f.call(t, http.MethodPost, "/auth/confirm", "", openapi.Confirmation{Token: f.mailToken(t)}, http.StatusOK, nil)
	f.signIn(t, userEmail, newPassword)
	f.fail(t, http.MethodPost, "/auth/sign-in", "", openapi.SignIn{Email: userEmail, Password: userPassword}, http.StatusForbidden, openapi.INVALIDCREDENTIALS)
}

func TestChangeOwnAccount(t *testing.T) {
	f := newAuthFixture(t)
	token := f.signUp(t)

	f.fail(t, http.MethodPost, "/auth/change-password", token, openapi.ChangePassword{
		OldPassword: "wrong", NewPassword: "changed", CaptchaText: tst.CaptchaText, CaptchaToken: "token",
	}, http.StatusForbidden, openapi.INVALIDCREDENTIALS)
	f.call(t, http.MethodPost, "/auth/change-password", token, openapi.ChangePassword{
		OldPassword: userPassword, NewPassword: "changed", CaptchaText: tst.CaptchaText, CaptchaToken: "token",
	}, http.StatusOK, nil)

	f.call(t, http.MethodPost, "/auth/change-email", token, openapi.ChangeEmail{
		Email: "Changed@Auth.org", Password: "changed", CaptchaText: tst.CaptchaText, CaptchaToken: "token",
	}, http.StatusOK, nil)
	f.signIn(t, "changed@auth.org", "changed")

	f.call(t, http.MethodPost, "/auth/change-user-attributes", token, openapi.ChangeUserAttributes{
		Attributes:  []openapi.AttributeValueData{{Key: "name", Value: "Changed"}},
		CaptchaText: tst.CaptchaText, CaptchaToken: "token",
	}, http.StatusOK, nil)
	assert.Equal(t, "Changed", *(*f.userDetail(t, token).Attributes)[0].Value)
}

func TestRefresh(t *testing.T) {
	f := newAuthFixture(t)
	f.signUp(t)
	accessToken, refreshToken := f.signIn(t, userEmail, userPassword)

	var refreshed openapi.AuthenticationResponse
	f.call(t, http.MethodPost, "/auth/refresh", "", openapi.Refresh{RefreshToken: refreshToken}, http.StatusOK, &refreshed)
	f.userDetail(t, *refreshed.AccessToken)
	assert.Equal(t, refreshToken, *refreshed.RefreshToken)

	f.fail(t, http.MethodPost, "/auth/refresh", "", openapi.Refresh{RefreshToken: accessToken}, http.StatusBadRequest, openapi.INVALIDTOKEN)
	f.fail(t, http.MethodGet, "/auth/user-detail", refreshToken, nil, http.StatusUnauthorized, openapi.UNAUTHORIZED)

	// A disabled user is out at once, tokens or not.
	user, err := f.userRepository.GetUserByEmail(t.Context(), userEmail)
	require.NoError(t, err)
	_, err = f.userRepository.SetUserEnabled(t.Context(), user.ID, false)
	require.NoError(t, err)
	f.fail(t, http.MethodPost, "/auth/refresh", "", openapi.Refresh{RefreshToken: refreshToken}, http.StatusForbidden, openapi.USERNOTENABLED)
	f.fail(t, http.MethodGet, "/auth/user-detail", accessToken, nil, http.StatusForbidden, openapi.USERNOTENABLED)
	f.fail(t, http.MethodPost, "/auth/sign-in", "", openapi.SignIn{Email: userEmail, Password: userPassword}, http.StatusForbidden, openapi.USERNOTENABLED)
}

func TestUnexpectedErrorStaysHidden(t *testing.T) {
	f := newAuthFixture(t)
	f.signUp(t)
	f.mail.SetError(errors.New("smtp password rejected"))

	var result openapi.ErrorMessage
	f.call(t, http.MethodPost, "/auth/reset-password", "", openapi.ResetPassword{
		Email: userEmail, CaptchaText: tst.CaptchaText, CaptchaToken: "token",
	}, http.StatusInternalServerError, &result)
	assert.Equal(t, "unexpected server error", *result.Message)
}
