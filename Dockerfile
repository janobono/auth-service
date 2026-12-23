# Stage1: build
FROM public.ecr.aws/docker/library/golang:1.27-alpine AS builder

WORKDIR /app

COPY . .

RUN go install github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.8.2
RUN mkdir -p ./generated/openapi
RUN oapi-codegen -config ./openapi/auth-service-oapi-cfg.yaml ./openapi/auth-service.yaml

RUN apk update && apk add --no-cache make protobuf-dev
RUN go install google.golang.org/protobuf/cmd/protoc-gen-go@latest && \
    go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
RUN mkdir -p generated/proto
RUN protoc -I=proto \
		--go_out=generated/proto \
		--go_opt=paths=source_relative \
		--go_opt=Mauth/auth.proto=github.com/janobono/auth-service/generated/proto/auth \
		--go-grpc_out=generated/proto \
		--go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Mauth/auth.proto=github.com/janobono/auth-service/generated/proto/auth \
		auth/auth.proto
RUN protoc -I=proto \
		--go_out=generated/proto \
		--go_opt=paths=source_relative \
		--go_opt=Mcaptcha/captcha.proto=github.com/janobono/auth-service/generated/proto/captcha \
		--go-grpc_out=generated/proto \
		--go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Mcaptcha/captcha.proto=github.com/janobono/auth-service/generated/proto/captcha \
		captcha/captcha.proto
RUN protoc -I=proto \
		--go_out=generated/proto \
		--go_opt=paths=source_relative \
		--go_opt=Muser/user.proto=github.com/janobono/auth-service/generated/proto/user \
		--go-grpc_out=generated/proto \
		--go-grpc_opt=paths=source_relative \
		--go-grpc_opt=Muser/user.proto=github.com/janobono/auth-service/generated/proto/user \
		user/user.proto

RUN go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
RUN mkdir -p generated/sqlc
RUN sqlc generate -f db/sqlc.yaml

RUN go mod download
RUN CGO_ENABLED=0 GOOS=linux go build -o bin/auth-service ./cmd/main.go

# Stage2: Final image
FROM gcr.io/distroless/static:nonroot

WORKDIR /app

# Copy binary from builder
COPY --from=builder /app/bin/auth-service .
COPY migrations /app/migrations
COPY templates /app/templates

# Default command
ENTRYPOINT ["/app/auth-service"]
