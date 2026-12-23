package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type ServerConfig struct {
	Prod           bool
	GRPCAddress    string
	HTTPAddress    string
	ContextPath    string
	DbConfig       *DbConfig
	MailConfig     *MailConfig
	CaptchaConfig  *CaptchaConfig
	SecurityConfig *SecurityConfig
	CorsConfig     *CorsConfig
	AppConfig      *AppConfig
}

type DbConfig struct {
	Url            string
	User           string
	Password       string
	MaxConnections int
	MinConnections int
	MigrationsUrl  string
}

type MailConfig struct {
	Host                         string
	Port                         int
	User                         string
	Password                     string
	AuthEnabled                  bool
	TlsEnabled                   bool
	SignUpMailSubject            string
	SignUpMailTemplateUrl        string
	ResetPasswordMailSubject     string
	ResetPasswordMailTemplateUrl string
}

// CaptchaConfig is the connection to captcha-service.
type CaptchaConfig struct {
	ServiceUrl string // host:port of its gRPC interface
}

type SecurityConfig struct {
	ReadAuthorities          []string
	WriteAuthorities         []string
	DefaultUsername          string
	DefaultPassword          string
	TokenIssuer              string
	AccessTokenExpiresIn     time.Duration
	AccessTokenJwkExpiresIn  time.Duration
	RefreshTokenExpiresIn    time.Duration
	RefreshTokenJwkExpiresIn time.Duration
	ContentTokenExpiresIn    time.Duration
	ContentTokenJwkExpiresIn time.Duration
}

type CorsConfig struct {
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	AllowCredentials bool
	ExposedHeaders   []string
	MaxAge           time.Duration
}

type AppConfig struct {
	ConfirmationWebUrl            string
	ConfirmationPath              string
	SignUpConfirmationMailEnabled bool
	PasswordCharacters            string
	PasswordLength                int
	MandatoryUserAttributes       map[string]string
	MandatoryUserAuthorities      []string
}

func InitConfig() *ServerConfig {
	err := godotenv.Load(".env.local")
	if err != nil {
		log.Println("No .env.local file found")
	}

	// Needed only when MAIL_AUTH_ENABLED is true.
	mailPassword, _ := EnvSafe("MAIL_PASSWORD")

	return &ServerConfig{
		Prod:        EnvBool("PROD"),
		GRPCAddress: Env("GRPC_ADDRESS"),
		HTTPAddress: Env("HTTP_ADDRESS"),
		ContextPath: Env("CONTEXT_PATH"),
		DbConfig: &DbConfig{
			Url:            Env("DB_URL"),
			User:           Env("DB_USER"),
			Password:       Env("DB_PASSWORD"),
			MaxConnections: EnvInt("DB_MAX_CONNECTIONS"),
			MinConnections: EnvInt("DB_MIN_CONNECTIONS"),
			MigrationsUrl:  Env("DB_MIGRATIONS_URL"),
		},
		MailConfig: &MailConfig{
			Host:                         Env("MAIL_HOST"),
			Port:                         EnvInt("MAIL_PORT"),
			User:                         Env("MAIL_USER"),
			Password:                     mailPassword,
			AuthEnabled:                  EnvBool("MAIL_AUTH_ENABLED"),
			TlsEnabled:                   EnvBool("MAIL_TLS_ENABLED"),
			SignUpMailSubject:            Env("MAIL_SIGN_UP_MAIL_SUBJECT"),
			SignUpMailTemplateUrl:        Env("MAIL_SIGN_UP_MAIL_TEMPLATE_URL"),
			ResetPasswordMailSubject:     Env("MAIL_RESET_PASSWORD_MAIL_SUBJECT"),
			ResetPasswordMailTemplateUrl: Env("MAIL_RESET_PASSWORD_MAIL_TEMPLATE_URL"),
		},
		CaptchaConfig: &CaptchaConfig{
			ServiceUrl: Env("CAPTCHA_SERVICE_URL"),
		},
		SecurityConfig: &SecurityConfig{
			ReadAuthorities:          EnvSlice("SECURITY_READ_AUTHORITIES"),
			WriteAuthorities:         EnvSlice("SECURITY_WRITE_AUTHORITIES"),
			DefaultUsername:          Env("SECURITY_DEFAULT_USERNAME"),
			DefaultPassword:          Env("SECURITY_DEFAULT_PASSWORD"),
			TokenIssuer:              Env("SECURITY_TOKEN_ISSUER"),
			AccessTokenExpiresIn:     time.Duration(EnvInt("SECURITY_ACCESS_TOKEN_EXPIRES_IN")) * time.Minute,
			AccessTokenJwkExpiresIn:  time.Duration(EnvInt("SECURITY_ACCESS_TOKEN_JWK_EXPIRES_IN")) * time.Minute,
			RefreshTokenExpiresIn:    time.Duration(EnvInt("SECURITY_REFRESH_TOKEN_EXPIRES_IN")) * time.Minute,
			RefreshTokenJwkExpiresIn: time.Duration(EnvInt("SECURITY_REFRESH_TOKEN_JWK_EXPIRES_IN")) * time.Minute,
			ContentTokenExpiresIn:    time.Duration(EnvInt("SECURITY_CONTENT_TOKEN_EXPIRES_IN")) * time.Minute,
			ContentTokenJwkExpiresIn: time.Duration(EnvInt("SECURITY_CONTENT_TOKEN_JWK_EXPIRES_IN")) * time.Minute,
		},
		CorsConfig: &CorsConfig{
			AllowedOrigins:   EnvSlice("CORS_ALLOWED_ORIGINS"),
			AllowedMethods:   EnvSlice("CORS_ALLOWED_METHODS"),
			AllowedHeaders:   EnvSlice("CORS_ALLOWED_HEADERS"),
			ExposedHeaders:   EnvSlice("CORS_EXPOSED_HEADERS"),
			AllowCredentials: EnvBool("CORS_ALLOW_CREDENTIALS"),
			MaxAge:           time.Duration(EnvInt("CORS_MAX_AGE")) * time.Hour,
		},
		AppConfig: &AppConfig{
			ConfirmationWebUrl:            Env("APP_CONFIRMATION_WEB_URL"),
			ConfirmationPath:              Env("APP_CONFIRMATION_PATH"),
			SignUpConfirmationMailEnabled: EnvBool("APP_SIGN_UP_MAIL_CONFIRMATION"),
			PasswordCharacters:            Env("APP_PASSWORD_CHARACTERS"),
			PasswordLength:                EnvInt("APP_PASSWORD_LENGTH"),
			MandatoryUserAttributes:       EnvMap("APP_MANDATORY_USER_ATTRIBUTES"),
			MandatoryUserAuthorities:      EnvSliceOptional("APP_MANDATORY_USER_AUTHORITIES"),
		},
	}
}

func EnvSafe(key string) (string, error) {
	env, ok := os.LookupEnv(key)

	if !ok || strings.TrimSpace(env) == "" {
		return "", fmt.Errorf("configuration property %s not set", key)
	}

	return env, nil
}

func Env(key string) string {
	env, err := EnvSafe(key)

	if err != nil {
		log.Fatal(err)
	}

	return env
}

func EnvInt(key string) int {
	s := Env(key)

	result, err := strconv.Atoi(s)
	if err != nil {
		log.Fatalf("configuration property %s wrong format: %v", key, err)
	}

	return result
}

func EnvBool(key string) bool {
	s := Env(key)

	result, err := strconv.ParseBool(s)
	if err != nil {
		log.Fatalf("configuration property %s wrong format: %v", key, err)
	}

	return result
}

func EnvSlice(key string) []string {
	s := Env(key)

	values := strings.Split(s, ",")
	for i, value := range values {
		values[i] = strings.TrimSpace(value)
	}

	return values
}

// EnvSliceOptional returns an empty slice when the property is not set.
func EnvSliceOptional(key string) []string {
	if _, err := EnvSafe(key); err != nil {
		return []string{}
	}

	return EnvSlice(key)
}

// EnvMap parses key=value pairs separated by commas. The property is optional.
func EnvMap(key string) map[string]string {
	result := make(map[string]string)

	for _, entry := range EnvSliceOptional(key) {
		if entry == "" {
			continue
		}

		k, v, ok := strings.Cut(entry, "=")
		if !ok || strings.TrimSpace(k) == "" {
			log.Fatalf("configuration property %s wrong format: %q is not key=value", key, entry)
		}
		result[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}

	return result
}
