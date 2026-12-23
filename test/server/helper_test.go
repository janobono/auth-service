package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/config"
	tst "github.com/janobono/auth-service/test"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/require"
)

var testDbCfg *config.DbConfig

func TestMain(m *testing.M) {
	ctx := context.Background()

	postgresContainer, err := tst.StartPostgresContainer(ctx)
	if err != nil {
		log.Fatalf("could not start container: %v", err)
	}
	testDbCfg = postgresContainer.DbConfig

	code := m.Run()

	_ = postgresContainer.Container.Terminate(ctx)
	os.Exit(code)
}

const (
	adminEmail    = "simple@auth.org"
	adminPassword = "simple"
)

func setEnv(t *testing.T, httpAddress, grpcAddress string) {
	t.Helper()
	templates := "file://" + filepath.Join(tst.RootDir(), "templates")
	for key, value := range map[string]string{
		"PROD":         "false",
		"HTTP_ADDRESS": httpAddress,
		"GRPC_ADDRESS": grpcAddress,
		"CONTEXT_PATH": "/api",

		"APP_CAPTCHA_SERVICE_URL":        "127.0.0.1:1",
		"APP_CONFIRMATION_WEB_URL":       "http://localhost:5173",
		"APP_CONFIRMATION_PATH":          "/confirm?token=",
		"APP_SIGN_UP_MAIL_CONFIRMATION":  "true",
		"APP_PASSWORD_CHARACTERS":        "abcdefghijklmnopqrstuvwxyz0123456789",
		"APP_PASSWORD_LENGTH":            "8",
		"APP_MANDATORY_USER_ATTRIBUTES":  "",
		"APP_MANDATORY_USER_AUTHORITIES": "customer",

		"CORS_ALLOWED_ORIGINS":   "http://localhost:5173",
		"CORS_ALLOWED_METHODS":   "GET,POST,PUT,PATCH,DELETE",
		"CORS_ALLOWED_HEADERS":   "Origin,Content-Type,Accept,Authorization",
		"CORS_EXPOSED_HEADERS":   "Content-Length",
		"CORS_ALLOW_CREDENTIALS": "true",
		"CORS_MAX_AGE":           "12",

		"DB_URL":             testDbCfg.Url,
		"DB_USER":            testDbCfg.User,
		"DB_PASSWORD":        testDbCfg.Password,
		"DB_MAX_CONNECTIONS": strconv.Itoa(testDbCfg.MaxConnections),
		"DB_MIN_CONNECTIONS": strconv.Itoa(testDbCfg.MinConnections),
		"DB_MIGRATIONS_URL":  testDbCfg.MigrationsUrl,

		"MAIL_HOST":                             "127.0.0.1",
		"MAIL_PORT":                             "1025",
		"MAIL_USER":                             "no-reply@auth.org",
		"MAIL_PASSWORD":                         "",
		"MAIL_AUTH_ENABLED":                     "false",
		"MAIL_TLS_ENABLED":                      "false",
		"MAIL_SIGN_UP_MAIL_SUBJECT":             "Sign up",
		"MAIL_SIGN_UP_MAIL_TEMPLATE_URL":        templates + "/sign_up.html",
		"MAIL_RESET_PASSWORD_MAIL_SUBJECT":      "Reset password",
		"MAIL_RESET_PASSWORD_MAIL_TEMPLATE_URL": templates + "/reset_password.html",

		"SECURITY_READ_AUTHORITIES":             "manager",
		"SECURITY_WRITE_AUTHORITIES":            "admin",
		"SECURITY_DEFAULT_USERNAME":             adminEmail,
		"SECURITY_DEFAULT_PASSWORD":             "$2a$10$gRKMsjTON2A4b5PDIgjej.EZPvzVaKRj52Mug/9bfQBzAYmVF0Cae",
		"SECURITY_TOKEN_ISSUER":                 "auth",
		"SECURITY_ACCESS_TOKEN_EXPIRES_IN":      "30",
		"SECURITY_ACCESS_TOKEN_JWK_EXPIRES_IN":  "720",
		"SECURITY_REFRESH_TOKEN_EXPIRES_IN":     "10080",
		"SECURITY_REFRESH_TOKEN_JWK_EXPIRES_IN": "20160",
		"SECURITY_CONTENT_TOKEN_EXPIRES_IN":     "10080",
		"SECURITY_CONTENT_TOKEN_JWK_EXPIRES_IN": "20160",
	} {
		t.Setenv(key, value)
	}
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()
	return l.Addr().String()
}

// api calls the HTTP interface and checks the status of every response.
type api struct {
	baseURL string
}

// call sends body as JSON (a string is sent as it is) and decodes the response into
// result, unless it is nil.
func (a api) call(t *testing.T, method, path, token string, body any, wantStatus int, result any) {
	t.Helper()

	var payload []byte
	switch value := body.(type) {
	case nil:
	case string:
		payload = []byte(value)
	default:
		var err error
		payload, err = json.Marshal(value)
		require.NoError(t, err)
	}

	request, err := http.NewRequestWithContext(t.Context(), method, a.baseURL+path, bytes.NewReader(payload))
	require.NoError(t, err)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}

	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer response.Body.Close()
	content, err := io.ReadAll(response.Body)
	require.NoError(t, err)
	require.Equal(t, wantStatus, response.StatusCode, "%s %s: %s", method, path, content)

	if result != nil {
		require.NoError(t, json.Unmarshal(content, result))
	}
}

func (a api) fail(t *testing.T, method, path, token string, body any, wantStatus int, wantCode openapi.ErrorCode) {
	t.Helper()
	var result openapi.ErrorMessage
	a.call(t, method, path, token, body, wantStatus, &result)
	require.NotNil(t, result.Code)
	require.Equal(t, wantCode, *result.Code)
}

func (a api) signIn(t *testing.T, email, password string) (accessToken, refreshToken string) {
	t.Helper()
	var result openapi.AuthenticationResponse
	a.call(t, http.MethodPost, "/auth/sign-in", "", openapi.SignIn{
		Email: openapi_types.Email(email), Password: password,
	}, http.StatusOK, &result)
	return *result.AccessToken, *result.RefreshToken
}
