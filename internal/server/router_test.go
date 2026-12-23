package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/internal/config"
	"github.com/janobono/auth-service/internal/service"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/stretchr/testify/require"
)

func TestNewRouter_RegistersExpectedRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	paths := []string{
		"GET /attributes", "POST /attributes",
		"DELETE /attributes/:id", "GET /attributes/:id", "PUT /attributes/:id",
		"POST /auth/change-email", "POST /auth/change-password", "POST /auth/change-user-attributes",
		"POST /auth/confirm", "POST /auth/refresh", "POST /auth/resend-confirmation",
		"POST /auth/reset-password", "POST /auth/sign-in", "POST /auth/sign-up",
		"GET /auth/user-detail",
		"GET /authorities", "POST /authorities",
		"DELETE /authorities/:id", "GET /authorities/:id", "PUT /authorities/:id",
		"GET /livez", "GET /readyz", "GET /.well-known/jwks.json",
		"GET /users", "POST /users", "DELETE /users/:id", "GET /users/:id",
		"PATCH /users/:id/attributes", "PATCH /users/:id/authorities", "PATCH /users/:id/confirm",
		"PATCH /users/:id/email", "PATCH /users/:id/enable",
	}

	for contextPath, prefix := range map[string]string{"/api": "/api", "/": ""} {
		t.Run(contextPath, func(t *testing.T) {
			expected := make(map[string]string, len(paths))
			for _, route := range paths {
				method, path, _ := strings.Cut(route, " ")
				expected[httpRouteKey(method, prefix+path)] = "wrapper"
			}

			router := NewRouter(stubDependencies{serverConfig: authTestServerConfig(contextPath)})
			require.Equal(t, expected, routeKinds(routeSet(router)))
		})
	}
}

// TestNewRouter_Security checks who is let through to every secured route.
func TestNewRouter_Security(t *testing.T) {
	gin.SetMode(gin.TestMode)

	public := map[string]bool{
		"POST /auth/confirm": true, "POST /auth/refresh": true, "POST /auth/resend-confirmation": true,
		"POST /auth/reset-password": true, "POST /auth/sign-in": true, "POST /auth/sign-up": true,
		"GET /livez": true, "GET /readyz": true, "GET /.well-known/jwks.json": true,
	}

	status := func(route gin.RouteInfo, authorities ...string) int {
		router := NewRouter(stubDependencies{
			serverConfig: authTestServerConfig("/"),
			jwtService:   stubJwtService{id: &openapi_types.UUID{1}},
			userService:  stubUserService{user: testUser(true, authorities...)},
		})
		path := strings.Replace(route.Path, ":id", "not-a-uuid", 1)
		request := httptest.NewRequest(route.Method, path, strings.NewReader("{"))
		if authorities != nil {
			request.Header.Set("Authorization", "Bearer test-token")
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		return recorder.Code
	}

	for _, route := range NewRouter(stubDependencies{serverConfig: authTestServerConfig("/")}).Routes() {
		key := httpRouteKey(route.Method, route.Path)
		if public[key] {
			continue
		}
		t.Run(key, func(t *testing.T) {
			require.Equal(t, http.StatusUnauthorized, status(route), "no token")
			if strings.HasPrefix(route.Path, "/auth/") {
				require.NotEqual(t, http.StatusForbidden, status(route, "other"))
				return
			}
			require.Equal(t, http.StatusForbidden, status(route, "other"))
			if route.Method == http.MethodGet {
				require.NotEqual(t, http.StatusForbidden, status(route, "reader"))
			} else {
				require.Equal(t, http.StatusForbidden, status(route, "reader"))
			}
			require.NotEqual(t, http.StatusForbidden, status(route, "writer"))
		})
	}
}

func authTestServerConfig(contextPath string) *config.ServerConfig {
	return &config.ServerConfig{
		ContextPath: contextPath,
		SecurityConfig: &config.SecurityConfig{
			ReadAuthorities:  []string{"reader"},
			WriteAuthorities: []string{"writer"},
		},
		CorsConfig: &config.CorsConfig{
			AllowedOrigins: []string{"http://localhost:3000"},
			AllowedMethods: []string{"GET", "POST", "PATCH", "DELETE", "OPTIONS"},
			AllowedHeaders: []string{"Authorization", "Content-Type"},
			ExposedHeaders: []string{},
			MaxAge:         time.Hour,
		},
	}
}

type stubDependencies struct {
	Dependencies // panics when a test reaches a service it did not provide
	serverConfig *config.ServerConfig
	jwtService   service.JwtService
	userService  service.UserService
}

func (d stubDependencies) ServerConfig() *config.ServerConfig { return d.serverConfig }
func (d stubDependencies) JwtService() service.JwtService     { return d.jwtService }
func (d stubDependencies) UserService() service.UserService   { return d.userService }

func routeSet(router *gin.Engine) map[string]string {
	routes := make(map[string]string, len(router.Routes()))
	for _, route := range router.Routes() {
		routes[httpRouteKey(route.Method, route.Path)] = route.Handler
	}
	return routes
}

func routeKinds(routes map[string]string) map[string]string {
	kinds := make(map[string]string, len(routes))
	for route, handler := range routes {
		switch {
		case strings.Contains(handler, "ServerInterfaceWrapper"):
			kinds[route] = "wrapper"
		default:
			kinds[route] = handler
		}
	}
	return kinds
}

func httpRouteKey(method, path string) string {
	return method + " " + path
}
