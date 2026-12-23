package tst

import (
	"context"
	"net/http"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/client"
	"github.com/janobono/auth-service/internal/common"
)

// CaptchaText is the only answer TstCaptchaClient accepts.
const CaptchaText = "1234abcd"

var _ client.CaptchaClient = (*TstCaptchaClient)(nil)

// TstCaptchaClient stands in for captcha-service.
type TstCaptchaClient struct{}

func (t *TstCaptchaClient) Validate(_ context.Context, text, _ string) error {
	if text != CaptchaText {
		return common.NewServiceError(http.StatusBadRequest, string(openapi.INVALIDCAPTCHA), "Invalid captcha")
	}
	return nil
}
