package server

import (
	"log/slog"
	"net"

	"github.com/janobono/auth-service/generated/proto/auth"
	"github.com/janobono/auth-service/generated/proto/user"
	"google.golang.org/grpc"
)

type GrpcServer struct {
	dependencies Dependencies
}

func NewGrpcServer(dependencies Dependencies) *GrpcServer {
	return &GrpcServer{dependencies}
}

func (s *GrpcServer) Start() *grpc.Server {
	slog.Info("Starting gRPC server...")

	lis, err := net.Listen("tcp", s.dependencies.ServerConfig().GRPCAddress)
	if err != nil {
		slog.Error("Failed to listen", "error", err)
		panic(err)
	}

	grpcServer := grpc.NewServer(grpc.UnaryInterceptor(grpcSecurityInterceptor(s.dependencies)))

	auth.RegisterAuthServiceServer(grpcServer, NewAuthServer(s.dependencies))
	user.RegisterUserServiceServer(grpcServer, NewUserServer(s.dependencies))

	go func() {
		if err := grpcServer.Serve(lis); err != nil {
			slog.Error("Failed to serve", "error", err)
			panic(err)
		}
	}()

	slog.Info("gRPC server started", "port", s.dependencies.ServerConfig().GRPCAddress)
	return grpcServer
}
