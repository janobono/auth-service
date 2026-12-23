package server

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/janobono/auth-service/generated/openapi"
	"github.com/janobono/auth-service/internal/common"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const grpcErrorDomain = "auth-service"

func grpcServiceError(err error) error {
	var serviceError *common.ServiceError
	if !errors.As(err, &serviceError) {
		slog.Error("Unhandled error", "error", err)
		return grpcError(codes.Internal, openapi.UNKNOWN, "unexpected server error")
	}

	code := codes.Internal
	switch serviceError.Status {
	case http.StatusBadRequest:
		code = codes.InvalidArgument
	case http.StatusUnauthorized:
		code = codes.Unauthenticated
	case http.StatusForbidden:
		code = codes.PermissionDenied
	case http.StatusNotFound:
		code = codes.NotFound
	case http.StatusConflict:
		code = codes.AlreadyExists
	case http.StatusServiceUnavailable:
		code = codes.Unavailable
	}
	return grpcError(code, openapi.ErrorCode(serviceError.Code), serviceError.Message)
}

// grpcError carries the same error code as the REST API in the ErrorInfo reason.
func grpcError(code codes.Code, errorCode openapi.ErrorCode, message string) error {
	if code == codes.Internal {
		slog.Error("gRPC server error", "status", code, "error_code", errorCode, "message", message)
	} else {
		slog.Warn("gRPC client error", "status", code, "error_code", errorCode, "message", message)
	}

	result := status.New(code, message)
	detailed, err := result.WithDetails(&errdetails.ErrorInfo{Reason: string(errorCode), Domain: grpcErrorDomain})
	if err != nil {
		slog.Error("Unable to attach error details", "error", err)
		return result.Err()
	}
	return detailed.Err()
}
