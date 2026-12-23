package client_test

import (
	"io"
	"net"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/janobono/auth-service/internal/client"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/config"
	tst "github.com/janobono/auth-service/test"
	"github.com/stretchr/testify/require"
)

func TestSendEmail_WithMailpit(t *testing.T) {
	mailConfig := *mailPitContainer.MailConfig
	mailConfig.SignUpMailTemplateUrl = "file://" + filepath.Join(tst.RootDir(), "templates", "sign_up.html")
	mailConfig.ResetPasswordMailTemplateUrl = "file://" + filepath.Join(tst.RootDir(), "templates", "reset_password.html")
	mc := client.NewMailClient(&mailConfig)

	tests := []struct {
		template  string
		variables map[string]string
	}{
		{client.SignUpTemplate, map[string]string{"ConfirmationUrl": "http://localhost:5173/confirm/sign-up-token"}},
		{client.ResetPasswordTemplate, map[string]string{
			"ConfirmationUrl": "http://localhost:5173/confirm/reset-token",
			"NewPassword":     "s3cr3tpw",
		}},
	}

	for _, tt := range tests {
		t.Run(tt.template, func(t *testing.T) {
			tst.CleanMailpitInbox(mailPitContainer)

			require.NoError(t, mc.SendEmail(t.Context(), tt.template, &client.MailData{
				From:       "no-reply@example.com",
				Recipients: []string{"dest@example.com"},
				Cc:         []string{"cc@example.com"},
				Subject:    "Subject " + tt.template,
				Variables:  tt.variables,
				Attachments: []client.Attachment{
					{Filename: "readme.txt", ContentType: "text/plain", Data: []byte("hello attachment")},
				},
			}))

			got := tst.LatestMailpitMessage(mailPitContainer)
			require.NotEmpty(t, got.ID, "Mailpit should have received the message")
			require.Equal(t, "Subject "+tt.template, got.Subject)
			require.Equal(t, "no-reply@example.com", got.From.Address)
			require.Len(t, got.To, 1)
			require.Equal(t, "dest@example.com", got.To[0].Address)
			require.Len(t, got.Cc, 1)
			require.Equal(t, "cc@example.com", got.Cc[0].Address)

			resp, err := tst.LatestMailpitBody(mailPitContainer)
			require.NoError(t, err)
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			for _, value := range tt.variables {
				require.Contains(t, string(body), value)
			}
		})
	}
}

func TestSendEmail_ReturnsErrorWhenSmtpIsUnreachable(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	port := listener.Addr().(*net.TCPAddr).Port
	require.NoError(t, listener.Close()) // nothing listens here anymore

	mc := client.NewMailClient(&config.MailConfig{
		Host:                  "127.0.0.1",
		Port:                  port,
		SignUpMailTemplateUrl: filepath.Join(tst.RootDir(), "templates", "sign_up.html"),
	})

	err = mc.SendEmail(t.Context(), client.SignUpTemplate, &client.MailData{
		From:       "no-reply@example.com",
		Recipients: []string{"dest@example.com"},
		Subject:    "Unreachable",
		Variables:  map[string]string{"ConfirmationUrl": "http://localhost"},
	})

	var serviceError *common.ServiceError
	require.ErrorAs(t, err, &serviceError)
	require.Equal(t, http.StatusBadGateway, serviceError.Status)
}
