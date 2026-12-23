package client

import (
	"context"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/generated/proto/captcha"
	"github.com/janobono/auth-service/internal/common"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

type stubCaptchaServer struct {
	captcha.UnimplementedCaptchaServiceServer
	validate func(ctx context.Context, request *captcha.ValidateRequest) error
}

func (s *stubCaptchaServer) Validate(ctx context.Context, request *captcha.ValidateRequest) (*captcha.ValidateResponse, error) {
	return &captcha.ValidateResponse{}, s.validate(ctx, request)
}

func TestCaptchaClient_Validate(t *testing.T) {
	stub := &stubCaptchaServer{}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	captcha.RegisterCaptchaServiceServer(server, stub)
	go func() { _ = server.Serve(listener) }()
	defer server.Stop()

	connection, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer connection.Close()
	client := NewCaptchaClient(connection).(*captchaClient)

	t.Run("right answer", func(t *testing.T) {
		stub.validate = func(_ context.Context, request *captcha.ValidateRequest) error {
			if request.Text != "text" || request.Token != "token" {
				return status.Error(codes.InvalidArgument, "Invalid captcha")
			}
			return nil
		}
		require.NoError(t, client.Validate(t.Context(), "text", "token"))
		requireCaptchaError(t, client.Validate(t.Context(), "token", "text"), http.StatusBadRequest, openapi.INVALIDCAPTCHA)
	})

	for _, code := range []codes.Code{codes.Internal, codes.Unavailable, codes.Unimplemented} {
		t.Run(code.String(), func(t *testing.T) {
			stub.validate = func(context.Context, *captcha.ValidateRequest) error { return status.Error(code, "details") }
			requireCaptchaError(t, client.Validate(t.Context(), "text", "token"), http.StatusServiceUnavailable, openapi.UNKNOWN)
		})
	}

	t.Run("no answer in time", func(t *testing.T) {
		stub.validate = func(ctx context.Context, _ *captcha.ValidateRequest) error {
			<-ctx.Done()
			return ctx.Err()
		}
		slow := &captchaClient{client: client.client, timeout: 50 * time.Millisecond}
		requireCaptchaError(t, slow.Validate(t.Context(), "text", "token"), http.StatusServiceUnavailable, openapi.UNKNOWN)
	})

	t.Run("server is down", func(t *testing.T) {
		server.Stop()
		requireCaptchaError(t, client.Validate(t.Context(), "text", "token"), http.StatusServiceUnavailable, openapi.UNKNOWN)
	})
}

func requireCaptchaError(t *testing.T, err error, wantStatus int, wantCode openapi.ErrorCode) {
	t.Helper()
	var serviceError *common.ServiceError
	require.ErrorAs(t, err, &serviceError)
	require.Equal(t, wantStatus, serviceError.Status)
	require.Equal(t, string(wantCode), serviceError.Code)
}
