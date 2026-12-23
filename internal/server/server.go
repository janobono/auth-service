package server

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/janobono/auth-service/internal/client"
	cfg "github.com/janobono/auth-service/internal/config"
	"github.com/janobono/auth-service/internal/db"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

func Run(config *cfg.ServerConfig, dependencies Dependencies) {
	if config == nil {
		config = cfg.InitConfig()
	}

	initSlog(config)

	if dependencies == nil {
		dataSource := db.NewDataSource(config.DbConfig)
		defer dataSource.Close()

		initDefaultCredentials(config, dataSource)

		// Connects on the first call, so captcha-service may start later.
		captchaConnection, err := grpc.NewClient(
			config.AppConfig.CaptchaServiceUrl,
			grpc.WithTransportCredentials(insecure.NewCredentials()),
		)
		if err != nil {
			slog.Error("Failed to create captcha-service client", "error", err)
			panic(err)
		}
		defer captchaConnection.Close()

		dependencies = NewDependencies(
			config,
			dataSource,
			client.NewCaptchaClient(captchaConnection),
			client.NewMailClient(config.MailConfig),
		)
	}

	slog.Info("Starting server...")

	grpcServer := NewGrpcServer(dependencies).Start()
	httpServer := NewHttpServer(dependencies).Start()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	slog.Info("Server started. Press Ctrl+C to exit.")

	<-stop
	slog.Info("Shutting down server...")

	grpcServer.GracefulStop()
	slog.Info("gRPC server stopped gracefully")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		slog.Error("Http server forced to stop", "error", err)
	} else {
		slog.Info("Http server stopped gracefully")
	}

	slog.Info("Server shut down")
}
