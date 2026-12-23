package server

import (
	"github.com/janobono/auth-service/internal/client"
	"github.com/janobono/auth-service/internal/config"
	"github.com/janobono/auth-service/internal/db"
	"github.com/janobono/auth-service/internal/repository"
	"github.com/janobono/auth-service/internal/security"
	"github.com/janobono/auth-service/internal/service"
	"golang.org/x/crypto/bcrypt"
)

type Dependencies interface {
	ServerConfig() *config.ServerConfig
	AttributeService() service.AttributeService
	AuthService() service.AuthService
	AuthorityService() service.AuthorityService
	JwkService() service.JwkService
	JwtService() service.JwtService
	UserService() service.UserService
}

type dependencies struct {
	serverConfig     *config.ServerConfig
	attributeService service.AttributeService
	authService      service.AuthService
	authorityService service.AuthorityService
	jwkService       service.JwkService
	jwtService       service.JwtService
	userService      service.UserService
}

var _ Dependencies = (*dependencies)(nil)

func NewDependencies(
	serverConfig *config.ServerConfig,
	dataSource *db.DataSource,
	captchaClient client.CaptchaClient,
	mailClient client.MailClient,
) Dependencies {
	attributeRepository := repository.NewAttributeRepository(dataSource)
	authorityRepository := repository.NewAuthorityRepository(dataSource)
	jwkRepository := repository.NewJwkRepository(dataSource)
	userRepository := repository.NewUserRepository(dataSource)

	passwordEncoder := security.NewPasswordEncoder(bcrypt.DefaultCost)
	randomString := security.NewRandomString(serverConfig.AppConfig.PasswordCharacters, serverConfig.AppConfig.PasswordLength)

	jwtService := service.NewJwtService(serverConfig.SecurityConfig, jwkRepository)

	return &dependencies{
		serverConfig:     serverConfig,
		attributeService: service.NewAttributeService(attributeRepository),
		authService: service.NewAuthService(
			serverConfig.AppConfig,
			serverConfig.MailConfig,
			passwordEncoder,
			randomString,
			captchaClient,
			mailClient,
			jwtService,
			attributeRepository,
			authorityRepository,
			userRepository,
		),
		authorityService: service.NewAuthorityService(authorityRepository),
		jwkService:       service.NewJwkService(jwkRepository),
		jwtService:       jwtService,
		userService: service.NewUserService(
			passwordEncoder,
			randomString,
			attributeRepository,
			authorityRepository,
			userRepository,
		),
	}
}

func (d *dependencies) ServerConfig() *config.ServerConfig {
	return d.serverConfig
}

func (d *dependencies) AttributeService() service.AttributeService {
	return d.attributeService
}

func (d *dependencies) AuthService() service.AuthService {
	return d.authService
}

func (d *dependencies) AuthorityService() service.AuthorityService {
	return d.authorityService
}

func (d *dependencies) JwkService() service.JwkService {
	return d.jwkService
}

func (d *dependencies) JwtService() service.JwtService {
	return d.jwtService
}

func (d *dependencies) UserService() service.UserService {
	return d.userService
}
