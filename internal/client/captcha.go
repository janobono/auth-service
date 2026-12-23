package client

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/generated/proto/captcha"
	"github.com/janobono/auth-service/internal/common"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// validateTimeout limits one call of captcha-service.
const validateTimeout = 5 * time.Second

// CaptchaClient checks captcha answers.
type CaptchaClient interface {
	// Validate returns a ServiceError with INVALID_CAPTCHA when the text does not
	// match the token.
	Validate(ctx context.Context, text, token string) error
}

type captchaClient struct {
	client  captcha.CaptchaServiceClient
	timeout time.Duration
}

var _ CaptchaClient = (*captchaClient)(nil)

// NewCaptchaClient calls captcha-service over the connection, which stays owned by
// the caller.
func NewCaptchaClient(connection grpc.ClientConnInterface) CaptchaClient {
	return &captchaClient{
		client:  captcha.NewCaptchaServiceClient(connection),
		timeout: validateTimeout,
	}
}

func (c *captchaClient) Validate(ctx context.Context, text, token string) error {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	_, err := c.client.Validate(ctx, &captcha.ValidateRequest{Text: text, Token: token})
	if err == nil {
		return nil
	}

	if status.Code(err) == codes.InvalidArgument {
		return common.NewServiceError(http.StatusBadRequest, string(openapi.INVALIDCAPTCHA), "Invalid captcha")
	}

	// Nobody gets around the check while captcha-service is down.
	slog.Error("Captcha validation failed", "error", err)
	return common.NewServiceError(http.StatusServiceUnavailable, string(openapi.UNKNOWN), "captcha validation is not available")
}
