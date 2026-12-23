package server_test

import (
	"context"
	"net"
	"net/http"
	"syscall"
	"testing"
	"time"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/generated/proto/auth"
	"github.com/janobono/auth-service/generated/proto/captcha"
	"github.com/janobono/auth-service/generated/proto/user"
	"github.com/janobono/auth-service/internal/server"
	tst "github.com/janobono/auth-service/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// TestServer runs the whole service, configured by environment variables, and
// calls it over HTTP and gRPC as the default user.
func TestServer(t *testing.T) {
	tst.ResetDB(t, testDbCfg)
	httpAddress, grpcAddress := freeAddress(t), freeAddress(t)
	setEnv(t, httpAddress, grpcAddress)
	captchaServer := startCaptchaServer(t)

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		server.Run(nil, nil)
	}()

	rest := api{baseURL: "http://" + httpAddress + "/api"}
	require.Eventually(t, func() bool {
		resp, err := http.Get(rest.baseURL + "/readyz")
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 10*time.Second, 50*time.Millisecond)

	conn, err := grpc.NewClient(grpcAddress, grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()

	t.Run("health", func(t *testing.T) {
		for path, expected := range map[string]string{"/livez": "UP", "/readyz": "READY"} {
			var result openapi.HealthStatus
			rest.call(t, http.MethodGet, path, "", nil, http.StatusOK, &result)
			assert.Equal(t, expected, *result.Status)
		}
	})
	t.Run("jwks", func(t *testing.T) { testJwks(t, rest) })
	t.Run("attributes", func(t *testing.T) { testAttributes(t, rest) })
	t.Run("authorities", func(t *testing.T) { testAuthorities(t, rest) })
	t.Run("users", func(t *testing.T) { testUsers(t, rest) })
	t.Run("grpc", func(t *testing.T) { testGrpc(t, rest, conn) })
	t.Run("captcha", func(t *testing.T) { testCaptcha(t, rest, captchaServer) })

	require.NoError(t, syscall.Kill(syscall.Getpid(), syscall.SIGTERM))
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Fatal("server did not stop")
	}
}

// captchaServer is captcha-service that accepts only tst.CaptchaText.
type captchaServer struct {
	captcha.UnimplementedCaptchaServiceServer
}

func (captchaServer) Validate(ctx context.Context, request *captcha.ValidateRequest) (*captcha.ValidateResponse, error) {
	if err := (&tst.TstCaptchaClient{}).Validate(ctx, request.Text, request.Token); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	return &captcha.ValidateResponse{}, nil
}

func startCaptchaServer(t *testing.T) *grpc.Server {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Setenv("APP_CAPTCHA_SERVICE_URL", listener.Addr().String())

	result := grpc.NewServer()
	captcha.RegisterCaptchaServiceServer(result, captchaServer{})
	go func() { _ = result.Serve(listener) }()
	t.Cleanup(result.Stop)
	return result
}

func testCaptcha(t *testing.T, rest api, captchaServer *grpc.Server) {
	token, _ := rest.signIn(t, adminEmail, adminPassword)
	rest.call(t, http.MethodPost, "/authorities", token, openapi.AuthorityData{Authority: "customer"}, http.StatusCreated, nil)

	data := signUpData("new@auth.org")
	data.Attributes = []openapi.AttributeValueData{}
	data.CaptchaText = "wrong"
	rest.fail(t, http.MethodPost, "/auth/sign-up", "", data, http.StatusBadRequest, openapi.INVALIDCAPTCHA)
	data.CaptchaText = tst.CaptchaText
	rest.call(t, http.MethodPost, "/auth/sign-up", "", data, http.StatusCreated, nil)

	captchaServer.Stop()
	data.Email = "other@auth.org"
	rest.fail(t, http.MethodPost, "/auth/sign-up", "", data, http.StatusServiceUnavailable, openapi.UNKNOWN)
}

func testJwks(t *testing.T, rest api) {
	rest.signIn(t, adminEmail, adminPassword) // creates the keys

	var result openapi.JWKS
	rest.call(t, http.MethodGet, "/.well-known/jwks.json", "", nil, http.StatusOK, &result)
	require.NotNil(t, result.Keys)
	require.NotEmpty(t, *result.Keys)
	for _, key := range *result.Keys {
		assert.Equal(t, "RSA", key.Kty)
		assert.Equal(t, "AQAB", key.E)
		assert.NotEmpty(t, key.N)
	}
}

func testAttributes(t *testing.T, rest api) {
	token, _ := rest.signIn(t, adminEmail, adminPassword)

	var created openapi.AttributeDetail
	rest.call(t, http.MethodPost, "/attributes", token, openapi.AttributeData{Key: "nickname"}, http.StatusCreated, &created)
	path := "/attributes/" + created.Id.String()

	rest.fail(t, http.MethodPost, "/attributes", token, openapi.AttributeData{Key: "nickname"}, http.StatusConflict, openapi.INVALIDFIELD)
	rest.fail(t, http.MethodPost, "/attributes", token, openapi.AttributeData{Key: " "}, http.StatusBadRequest, openapi.INVALIDFIELD)
	rest.fail(t, http.MethodPost, "/attributes", token, "{", http.StatusBadRequest, openapi.INVALIDBODY)
	rest.fail(t, http.MethodPost, "/attributes", "", openapi.AttributeData{Key: "other"}, http.StatusUnauthorized, openapi.UNAUTHORIZED)

	var changed openapi.AttributeDetail
	rest.call(t, http.MethodPut, path, token, openapi.AttributeData{Key: "alias", Hidden: true}, http.StatusOK, &changed)
	assert.Equal(t, "alias", *changed.Key)
	assert.True(t, *changed.Hidden)

	var page openapi.AttributePage
	rest.call(t, http.MethodGet, "/attributes?searchField=alias", token, nil, http.StatusOK, &page)
	require.Len(t, *page.Content, 1)
	assert.Equal(t, int64(1), *page.TotalElements)
	assert.Equal(t, changed, (*page.Content)[0])

	rest.call(t, http.MethodDelete, path, token, nil, http.StatusOK, nil)
	rest.fail(t, http.MethodGet, path, token, nil, http.StatusNotFound, openapi.NOTFOUND)
}

func testAuthorities(t *testing.T, rest api) {
	token, _ := rest.signIn(t, adminEmail, adminPassword)

	var created openapi.AuthorityDetail
	rest.call(t, http.MethodPost, "/authorities", token, openapi.AuthorityData{Authority: "customer"}, http.StatusCreated, &created)
	path := "/authorities/" + created.Id.String()

	rest.fail(t, http.MethodPost, "/authorities", token, openapi.AuthorityData{Authority: "customer"}, http.StatusConflict, openapi.INVALIDFIELD)

	var page openapi.AuthorityPage
	rest.call(t, http.MethodGet, "/authorities?sort=authority%20DESC", token, nil, http.StatusOK, &page)
	names := make([]string, len(*page.Content))
	for i, authority := range *page.Content {
		names[i] = *authority.Authority
	}
	assert.Equal(t, []string{"manager", "customer", "admin"}, names)

	rest.call(t, http.MethodPut, path, token, openapi.AuthorityData{Authority: "client"}, http.StatusOK, nil)
	rest.call(t, http.MethodDelete, path, token, nil, http.StatusOK, nil)
	rest.fail(t, http.MethodGet, path, token, nil, http.StatusNotFound, openapi.NOTFOUND)
}

func testUsers(t *testing.T, rest api) {
	token, _ := rest.signIn(t, adminEmail, adminPassword)

	var created openapi.UserDetail
	rest.call(t, http.MethodPost, "/users", token, openapi.UserData{Email: "User@Auth.org", Enabled: true}, http.StatusCreated, &created)
	assert.Equal(t, "user@auth.org", string(*created.Email))
	path := "/users/" + created.Id.String()

	rest.fail(t, http.MethodPost, "/users", token, openapi.UserData{Email: "user@auth.org"}, http.StatusConflict, openapi.EMAILALREADYEXISTS)
	rest.fail(t, http.MethodPost, "/users", token, `{"email":"wrong","confirmed":true,"enabled":true}`, http.StatusBadRequest, openapi.INVALIDFIELD)

	var changed openapi.UserDetail
	rest.call(t, http.MethodPatch, path+"/authorities", token, openapi.UserAuthoritiesData{Authorities: []string{"manager"}}, http.StatusOK, &changed)
	require.Len(t, *changed.Authorities, 1)
	assert.Equal(t, "manager", *(*changed.Authorities)[0].Authority)
	rest.fail(t, http.MethodPatch, path+"/authorities", token, openapi.UserAuthoritiesData{Authorities: []string{"unknown"}}, http.StatusBadRequest, openapi.INVALIDFIELD)

	rest.call(t, http.MethodPatch, path+"/confirm", token, openapi.BooleanValue{Value: true}, http.StatusOK, &changed)
	assert.True(t, *changed.Confirmed)
	rest.call(t, http.MethodPatch, path+"/enable", token, openapi.BooleanValue{Value: false}, http.StatusOK, &changed)
	assert.False(t, *changed.Enabled)
	rest.call(t, http.MethodPatch, path+"/email", token, openapi.UserEmailData{Email: "changed@auth.org"}, http.StatusOK, &changed)
	assert.Equal(t, "changed@auth.org", string(*changed.Email))

	var admin openapi.UserDetail
	rest.call(t, http.MethodGet, "/auth/user-detail", token, nil, http.StatusOK, &admin)
	rest.fail(t, http.MethodDelete, "/users/"+admin.Id.String(), token, nil, http.StatusBadRequest, openapi.CANNOTMANAGEOWNACCOUNT)

	var page openapi.UserPage
	rest.call(t, http.MethodGet, "/users?email=changed&size=1", token, nil, http.StatusOK, &page)
	require.Len(t, *page.Content, 1)
	assert.Equal(t, created.Id, (*page.Content)[0].Id)

	rest.call(t, http.MethodDelete, path, token, nil, http.StatusOK, nil)
	rest.fail(t, http.MethodGet, path, token, nil, http.StatusNotFound, openapi.NOTFOUND)
}

func testGrpc(t *testing.T, rest api, conn *grpc.ClientConn) {
	authClient, userClient := auth.NewAuthServiceClient(conn), user.NewUserServiceClient(conn)

	signedIn, err := authClient.SignIn(t.Context(), &auth.SignInRequest{Email: adminEmail, Password: adminPassword})
	require.NoError(t, err)

	// Tokens are accepted by both protocols, whichever one issued them.
	rest.call(t, http.MethodGet, "/auth/user-detail", signedIn.AccessToken, nil, http.StatusOK, nil)
	token, _ := rest.signIn(t, adminEmail, adminPassword)
	ctx := metadata.AppendToOutgoingContext(t.Context(), "authorization", "Bearer "+token)

	detail, err := authClient.GetUser(ctx, &auth.GetUserRequest{})
	require.NoError(t, err)
	assert.Equal(t, adminEmail, detail.Email)
	assert.ElementsMatch(t, []string{"manager", "admin"}, detail.Authorities)

	refreshed, err := authClient.Refresh(t.Context(), &auth.RefreshRequest{RefreshToken: signedIn.RefreshToken})
	require.NoError(t, err)
	assert.NotEmpty(t, refreshed.AccessToken)

	page, err := userClient.SearchUsers(ctx, &user.SearchUsersRequest{Page: &user.PageData{Size: 10}, Email: adminEmail})
	require.NoError(t, err)
	require.Len(t, page.Data, 1)
	assert.Equal(t, detail.Id, page.Data[0].Id)
	assert.Equal(t, int64(1), page.Page.TotalElements)

	_, err = userClient.SearchUsers(ctx, &user.SearchUsersRequest{})
	require.NoError(t, err, "page is optional")

	found, err := userClient.GetUser(ctx, &user.GetUserRequest{Id: detail.Id})
	require.NoError(t, err)
	assert.Equal(t, adminEmail, found.Data.Email)

	for name, tt := range map[string]struct {
		call   func() error
		code   codes.Code
		reason openapi.ErrorCode
	}{
		"wrong password": {func() error {
			_, err := authClient.SignIn(t.Context(), &auth.SignInRequest{Email: adminEmail, Password: "wrong"})
			return err
		}, codes.PermissionDenied, openapi.INVALIDCREDENTIALS},
		"blank email": {func() error {
			_, err := authClient.SignIn(t.Context(), &auth.SignInRequest{Password: "wrong"})
			return err
		}, codes.InvalidArgument, openapi.INVALIDFIELD},
		"access token used as refresh token": {func() error {
			_, err := authClient.Refresh(t.Context(), &auth.RefreshRequest{RefreshToken: signedIn.AccessToken})
			return err
		}, codes.InvalidArgument, openapi.INVALIDTOKEN},
		"no token": {func() error {
			_, err := userClient.SearchUsers(t.Context(), &user.SearchUsersRequest{})
			return err
		}, codes.Unauthenticated, openapi.UNAUTHORIZED},
		"malformed id": {func() error { return getUser(ctx, userClient, "1") }, codes.InvalidArgument, openapi.INVALIDFIELD},
		"unknown id": {func() error {
			return getUser(ctx, userClient, "11111111-1111-1111-1111-111111111111")
		}, codes.NotFound, openapi.NOTFOUND},
	} {
		t.Run(name, func(t *testing.T) {
			result := status.Convert(tt.call())
			require.Equal(t, tt.code, result.Code())
			require.Len(t, result.Details(), 1)
			info, ok := result.Details()[0].(*errdetails.ErrorInfo)
			require.True(t, ok)
			require.Equal(t, string(tt.reason), info.Reason)
			require.Equal(t, "auth-service", info.Domain)
		})
	}
}

func getUser(ctx context.Context, userClient user.UserServiceClient, id string) error {
	_, err := userClient.GetUser(ctx, &user.GetUserRequest{Id: id})
	return err
}
