package client

import (
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/config"
	"github.com/stretchr/testify/require"
)

func TestSendEmail_TimesOutWhenSmtpDoesNotAnswer(t *testing.T) {
	// Connections are accepted by the kernel, but nobody sends the SMTP greeting.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer listener.Close()

	mc := &mailClient{
		mailConfig: &config.MailConfig{Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port},
		templates:  map[string]string{SignUpTemplate: "file://../../templates/sign_up.html"},
		timeout:    50 * time.Millisecond,
	}
	err = mc.SendEmail(t.Context(), SignUpTemplate, &MailData{
		From:       "from@example.com",
		Recipients: []string{"to@example.com"},
		Subject:    "Subject",
		Variables:  map[string]string{"ConfirmationUrl": "http://localhost/confirm"},
	})

	var serviceError *common.ServiceError
	require.ErrorAs(t, err, &serviceError)
	require.Equal(t, http.StatusBadGateway, serviceError.Status)
}

func TestFormatBody(t *testing.T) {
	mc := NewMailClient(&config.MailConfig{
		SignUpMailTemplateUrl:        "file://../../templates/sign_up.html",
		ResetPasswordMailTemplateUrl: "../../templates/reset_password.html",
	}).(*mailClient)

	body, err := mc.formatBody(SignUpTemplate, map[string]string{"ConfirmationUrl": "http://localhost/confirm?token=abc"})
	require.NoError(t, err)
	require.Contains(t, body, `href="http://localhost/confirm?token=abc"`)

	_, err = mc.formatBody(ResetPasswordTemplate, map[string]string{"ConfirmationUrl": "http://localhost"})
	require.ErrorContains(t, err, "NewPassword", "a missing variable must not reach the recipient")

	_, err = mc.formatBody("OTHER", nil)
	require.ErrorContains(t, err, "unsupported mail template")
}
