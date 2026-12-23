package server

import (
	"fmt"
	"strings"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/janobono/auth-service/generated/openapi"
)

func NewRouter(dependencies Dependencies) *gin.Engine {
	router := gin.New()
	router.Use(gin.Recovery())

	// CORS
	router.Use(cors.New(cors.Config{
		AllowOrigins:     dependencies.ServerConfig().CorsConfig.AllowedOrigins,
		AllowMethods:     dependencies.ServerConfig().CorsConfig.AllowedMethods,
		AllowHeaders:     dependencies.ServerConfig().CorsConfig.AllowedHeaders,
		ExposeHeaders:    dependencies.ServerConfig().CorsConfig.ExposedHeaders,
		AllowCredentials: dependencies.ServerConfig().CorsConfig.AllowCredentials,
		MaxAge:           dependencies.ServerConfig().CorsConfig.MaxAge,
	}))

	serverInterface := openapi.ServerInterfaceWrapper{
		Handler: NewHandler(dependencies),
		ErrorHandler: func(ctx *gin.Context, err error, statusCode int) {
			message := fmt.Sprintf("%v", err)
			if statusCode >= 400 && statusCode < 500 && strings.Contains(message, "parameter ") {
				RespondWithError(ctx, statusCode, openapi.INVALIDFIELD, message)
				return
			}

			if statusCode >= 400 && statusCode < 500 {
				RespondWithError(ctx, statusCode, openapi.INVALIDBODY, message)
				return
			}

			if statusCode >= 500 {
				RespondWithError(ctx, statusCode, openapi.UNKNOWN, message)
				return
			}

			RespondWithError(ctx, statusCode, openapi.UNKNOWN, message)
		},
	}

	base := router.Group(dependencies.ServerConfig().ContextPath)

	// The configuration guarantees at least one read and one write authority.
	user := authenticated(dependencies)
	read := requireAny(dependencies, readAuthorities(dependencies.ServerConfig().SecurityConfig)...)
	write := requireAny(dependencies, dependencies.ServerConfig().SecurityConfig.WriteAuthorities...)

	// attributes
	base.GET("/attributes", read, serverInterface.GetAttributes)
	base.POST("/attributes", write, serverInterface.AddAttribute)
	base.DELETE("/attributes/:id", write, serverInterface.DeleteAttribute)
	base.GET("/attributes/:id", read, serverInterface.GetAttribute)
	base.PUT("/attributes/:id", write, serverInterface.SetAttribute)

	// auth
	base.POST("/auth/change-email", user, serverInterface.ChangeEmail)
	base.POST("/auth/change-password", user, serverInterface.ChangePassword)
	base.POST("/auth/change-user-attributes", user, serverInterface.ChangeUserAttributes)
	base.POST("/auth/confirm", serverInterface.Confirm)
	base.POST("/auth/refresh", serverInterface.Refresh)
	base.POST("/auth/resend-confirmation", serverInterface.ResendConfirmation)
	base.POST("/auth/reset-password", serverInterface.ResetPassword)
	base.POST("/auth/sign-in", serverInterface.SignIn)
	base.POST("/auth/sign-up", serverInterface.SignUp)
	base.GET("/auth/user-detail", user, serverInterface.GetUserDetail)

	// authorities
	base.GET("/authorities", read, serverInterface.GetAuthorities)
	base.POST("/authorities", write, serverInterface.AddAuthority)
	base.DELETE("/authorities/:id", write, serverInterface.DeleteAuthority)
	base.GET("/authorities/:id", read, serverInterface.GetAuthority)
	base.PUT("/authorities/:id", write, serverInterface.SetAuthority)

	// health
	base.GET("/livez", serverInterface.Livez)
	base.GET("/readyz", serverInterface.Readyz)

	// jwks
	base.GET("/.well-known/jwks.json", serverInterface.GetJwks)

	// users
	base.GET("/users", read, serverInterface.GetUsers)
	base.POST("/users", write, serverInterface.AddUser)
	base.DELETE("/users/:id", write, serverInterface.DeleteUser)
	base.GET("/users/:id", read, serverInterface.GetUser)
	base.PATCH("/users/:id/attributes", write, serverInterface.SetAttributes)
	base.PATCH("/users/:id/authorities", write, serverInterface.SetAuthorities)
	base.PATCH("/users/:id/confirm", write, serverInterface.SetConfirmed)
	base.PATCH("/users/:id/email", write, serverInterface.SetEmail)
	base.PATCH("/users/:id/enable", write, serverInterface.SetEnabled)

	return router
}
