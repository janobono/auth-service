package client

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html/template"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"github.com/janobono/auth-service/internal/config"
	"gopkg.in/gomail.v2"
)

const (
	SignUpTemplate        = "SIGN_UP"
	ResetPasswordTemplate = "RESET_PASSWORD"
)

// sendTimeout limits one SMTP delivery.
const sendTimeout = 15 * time.Second

type Attachment struct {
	Filename    string
	ContentType string
	Data        []byte
}

type MailData struct {
	From        string
	Recipients  []string
	Cc          []string
	Subject     string
	Variables   map[string]string
	Attachments []Attachment
}

type MailClient interface {
	// SendEmail renders the template with the variables and delivers the mail over SMTP.
	SendEmail(ctx context.Context, template string, data *MailData) error
}

type mailClient struct {
	mailConfig *config.MailConfig
	templates  map[string]string
	timeout    time.Duration
}

var _ MailClient = (*mailClient)(nil)

func NewMailClient(mailConfig *config.MailConfig) MailClient {
	return &mailClient{
		mailConfig: mailConfig,
		templates: map[string]string{
			SignUpTemplate:        mailConfig.SignUpMailTemplateUrl,
			ResetPasswordTemplate: mailConfig.ResetPasswordMailTemplateUrl,
		},
		timeout: sendTimeout,
	}
}

func (mc *mailClient) SendEmail(ctx context.Context, template string, data *MailData) error {
	if err := validateMailData(data); err != nil {
		return err
	}

	body, err := mc.formatBody(template, data.Variables)
	if err != nil {
		return err
	}

	// Send synchronously so callers learn about delivery failures.
	if err := mc.sendWithTimeout(ctx, data, body); err != nil {
		slog.Error("Email send failed", "template", template, "error", err)
		return common.NewServiceError(http.StatusBadGateway, string(openapi.UNKNOWN), "email delivery failed")
	}
	return nil
}

func validateMailData(data *MailData) error {
	switch {
	case data == nil:
		return errors.New("mail data is nil")
	case strings.TrimSpace(data.From) == "":
		return errors.New("mail from is blank")
	case len(data.Recipients) == 0:
		return errors.New("mail has no recipients")
	case strings.TrimSpace(data.Subject) == "":
		return errors.New("mail subject is blank")
	}
	return nil
}

func (mc *mailClient) formatBody(templateName string, variables map[string]string) (string, error) {
	templateUrl, ok := mc.templates[templateName]
	if !ok {
		return "", fmt.Errorf("unsupported mail template: %s", templateName)
	}

	content, err := os.ReadFile(strings.TrimPrefix(templateUrl, "file://"))
	if err != nil {
		return "", fmt.Errorf("unable to read mail template %s: %w", templateName, err)
	}

	mailTemplate, err := template.New(templateName).Option("missingkey=error").Parse(string(content))
	if err != nil {
		return "", fmt.Errorf("unable to parse mail template %s: %w", templateName, err)
	}

	var buffer bytes.Buffer
	if err := mailTemplate.Execute(&buffer, variables); err != nil {
		return "", fmt.Errorf("unable to execute mail template %s: %w", templateName, err)
	}
	return buffer.String(), nil
}

// sendWithTimeout stops waiting for an SMTP server that does not answer. gomail
// limits only the dial and cannot be cancelled, so the delivery itself goes on in
// the background and may still succeed.
func (mc *mailClient) sendWithTimeout(ctx context.Context, data *MailData, body string) error {
	ctx, cancel := context.WithTimeout(ctx, mc.timeout)
	defer cancel()

	result := make(chan error, 1)
	go func() { result <- mc.send(data, body) }()

	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		return fmt.Errorf("smtp server did not answer: %w", ctx.Err())
	}
}

func (mc *mailClient) send(data *MailData, body string) error {
	message := gomail.NewMessage()
	message.SetHeader("From", data.From)
	message.SetHeader("To", data.Recipients...)
	if len(data.Cc) > 0 {
		message.SetHeader("Cc", data.Cc...)
	}
	message.SetHeader("Subject", data.Subject)
	message.SetBody("text/html", body)

	for _, attachment := range data.Attachments {
		message.Attach(
			attachment.Filename,
			gomail.SetHeader(map[string][]string{"Content-Type": {attachment.ContentType}}),
			gomail.SetCopyFunc(func(w io.Writer) error {
				_, err := w.Write(attachment.Data)
				return err
			}),
		)
	}

	dialer := gomail.NewDialer(mc.mailConfig.Host, mc.mailConfig.Port, mc.mailConfig.User, mc.mailConfig.Password)
	dialer.SSL = mc.mailConfig.TlsEnabled
	if !mc.mailConfig.AuthEnabled {
		dialer.Username = ""
		dialer.Password = ""
	}

	return dialer.DialAndSend(message)
}
