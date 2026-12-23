# auth-service

Authentication and authorization service written in Golang. It manages users with their attributes and authorities, issues
signed tokens over REST and gRPC, sends its own mails and keeps everything in PostgreSQL.

- [openapi contract](./openapi/auth-service.yaml)
- [auth proto contract](./proto/auth/auth.proto)
- [user proto contract](./proto/user/user.proto)
- [captcha proto contract](./proto/captcha/captcha.proto), copied from captcha-service
- [database schema](./migrations)

## captcha

Captchas are generated and checked by [captcha-service](https://github.com/janobono/captcha-service). A web application
gets the image and its token directly from there (`GET /captcha/generate`) and sends the token with the user's answer to
this service, which validates them over gRPC (`captcha.CaptchaService/Validate`).

This applies to every operation marked *captcha* below, sign-up included. When captcha-service can't be reached, they are
rejected with `503`, so nobody gets around the check; everything else keeps working. The connection is not encrypted, so
keep both services in a private network.

## mail

Mails are part of this service. It renders the [templates](./templates) and delivers them over SMTP:

- sign-up: a link that confirms the email address; the account works without it, `confirmed` only says it was opened
- password reset: a generated password and a link that activates it

A sign-up succeeds even if its mail can't be delivered, the mail can be requested again. The other operations report the
failure with `502`.

## build

```bash
./build.sh
```

or

```bash
docker build -t auth-service:latest .
```

## run

Build the images of auth-service and [captcha-service](https://github.com/janobono/captcha-service) first, then start them
together with PostgreSQL and [Mailpit](https://mailpit.axllent.org), which catches all mails:

```bash
docker compose up
```

| Service         | HTTP                      | gRPC              |
|:----------------|:--------------------------|:------------------|
| auth-service    | http://localhost:8080/api | `localhost:50052` |
| captcha-service | http://localhost:8082/api | `localhost:50053` |
| Mailpit         | http://localhost:8025     | -                 |

The compose file sets `CAPTCHA_TEST_CAPTCHA`, so every captcha has the same answer; remove it outside development.

## stop

```bash
docker compose down
```

## default credentials

In an empty database the service creates a user with all read and write authorities. The examples use
`simple@auth.org` with the password `simple`.

**Never run the service in production with these values.** Set `SECURITY_DEFAULT_USERNAME` and `SECURITY_DEFAULT_PASSWORD`
(a bcrypt hash) to your own before the first start; later changes have no effect.

## api

| REST (under `CONTEXT_PATH`)                                  | gRPC                           | Access                  | Description                                                       |
|:-------------------------------------------------------------|:-------------------------------|:------------------------|:------------------------------------------------------------------|
| `POST /auth/sign-up`                                         | -                              | public, captcha         | Creates an account and signs it in                                |
| `POST /auth/confirm`                                         | -                              | public                  | Confirms a sign-up or a password reset with the token from a mail |
| `POST /auth/resend-confirmation`                             | -                              | public, captcha         | Sends the sign-up mail again                                      |
| `POST /auth/reset-password`                                  | -                              | public, captcha         | Sends a new password, valid once it is confirmed                  |
| `POST /auth/sign-in`                                         | `auth.AuthService/SignIn`      | public                  | Returns an access and a refresh token                             |
| `POST /auth/refresh`                                         | `auth.AuthService/Refresh`     | public                  | Returns a new access token                                        |
| `GET /auth/user-detail`                                      | `auth.AuthService/GetUser`     | signed-in user          | Returns the signed-in user                                        |
| `POST /auth/change-email`                                    | -                              | signed-in user, captcha | Changes own email                                                 |
| `POST /auth/change-password`                                 | -                              | signed-in user, captcha | Changes own password                                              |
| `POST /auth/change-user-attributes`                          | -                              | signed-in user, captcha | Changes own attributes                                            |
| `GET /users`                                                 | `user.UserService/SearchUsers` | read                    | Searches users                                                    |
| `GET /users/{id}`                                            | `user.UserService/GetUser`     | read                    | Returns a user                                                    |
| `POST /users`, `DELETE /users/{id}`, `PATCH /users/{id}/...` | -                              | write                   | Manages users                                                     |
| `GET /attributes`, `GET /attributes/{id}`                    | -                              | read                    | Returns user attribute definitions                                |
| `POST`, `PUT`, `DELETE /attributes`                          | -                              | write                   | Manages user attribute definitions                                |
| `GET /authorities`, `GET /authorities/{id}`                  | -                              | read                    | Returns authorities                                               |
| `POST`, `PUT`, `DELETE /authorities`                         | -                              | write                   | Manages authorities                                               |
| `GET /.well-known/jwks.json`                                 | -                              | public                  | Public keys to verify tokens with                                 |
| `GET /livez`                                                 | -                              | public                  | Liveness probe                                                    |
| `GET /readyz`                                                | -                              | public                  | Readiness probe                                                   |

Send the access token in the `Authorization: Bearer <token>` header, over gRPC in the `authorization` metadata. *Read*
needs an authority from `SECURITY_READ_AUTHORITIES` or `SECURITY_WRITE_AUTHORITIES`, *write* one from
`SECURITY_WRITE_AUTHORITIES`. A disabled user loses access immediately.

Errors carry a code, in the `code` field over REST and in the `ErrorInfo` reason over gRPC:

| Code                      | REST          | gRPC                      | Meaning                                                                 |
|:--------------------------|:--------------|:--------------------------|:------------------------------------------------------------------------|
| INVALID_BODY              | 400           | -                         | The body is not valid JSON for the endpoint                             |
| INVALID_FIELD             | 400, 409      | `InvalidArgument`         | A value is blank, malformed, unknown or already used                    |
| INVALID_CAPTCHA           | 400           | -                         | The captcha text is wrong, or its token is invalid or expired           |
| INVALID_TOKEN             | 400           | `InvalidArgument`         | The refresh or confirmation token is invalid or expired                 |
| REQUIRED_ATTRIBUTE        | 400           | -                         | A required user attribute is missing                                    |
| EMAIL_ALREADY_EXISTS      | 400, 409      | -                         | The email belongs to another user                                       |
| CANNOT_MANAGE_OWN_ACCOUNT | 400           | -                         | Users can't manage themselves through `/users`                          |
| UNAUTHORIZED              | 401           | `Unauthenticated`         | The access token is missing, invalid or expired                         |
| INVALID_CREDENTIALS       | 403           | `PermissionDenied`        | Wrong password                                                          |
| USER_NOT_ENABLED          | 403           | `PermissionDenied`        | The account is disabled                                                 |
| FORBIDDEN                 | 403           | `PermissionDenied`        | The user has none of the needed authorities                             |
| NOT_FOUND                 | 404           | `NotFound`                | The object does not exist                                               |
| UNKNOWN                   | 500, 502, 503 | `Internal`, `Unavailable` | Unexpected error, mail not delivered (502), captcha not available (503) |

## make

If you have `make`, `Go` and `protoc` ([How to install the protocol buffer compiler](https://protobuf.dev/installation/)) installed, you can use these prepared targets:

- `tools` - to install the code generators
- `clean` - to delete all generated sources and binaries
- `generate-openapi` - generate source files from openapi (http) into `generated/openapi`
- `generate-proto` - generate source files from proto (gRPC) into `generated/proto`
- `generate-sqlc` - generate source files from SQL queries into `generated/sqlc`
- `generate` - to generate all sources
- `build` - default target will call generate and build everything
- `fmt` - format code
- `test` - run tests; needs a running Docker, which provides a temporary PostgreSQL and Mailpit
- `vet` - check code with vet

## local run

To start the service locally, follow these steps:

1. **Start PostgreSQL, Mailpit and captcha-service**

   ```bash
   docker compose -f infra.yaml up -d
   ```

   Without the captcha-service image, start only the first two; operations with a captcha then return `503`:

   ```bash
   docker compose -f infra.yaml up -d pg smtp
   ```

2. **Create `.env.local`** in the project root (or set the variables in your system):

   ```dotenv
   PROD=false
   GRPC_ADDRESS=:50052
   HTTP_ADDRESS=:8080
   CONTEXT_PATH=/api

   DB_URL=localhost:5432/app
   DB_USER=app
   DB_PASSWORD=app
   DB_MAX_CONNECTIONS=5
   DB_MIN_CONNECTIONS=2
   DB_MIGRATIONS_URL=file://migrations

   MAIL_HOST=localhost
   MAIL_PORT=1025
   MAIL_USER=app@auth.org
   MAIL_AUTH_ENABLED=false
   MAIL_TLS_ENABLED=false
   MAIL_SIGN_UP_MAIL_SUBJECT=Sign Up Confirmation
   MAIL_SIGN_UP_MAIL_TEMPLATE_URL=file://templates/sign_up.html
   MAIL_RESET_PASSWORD_MAIL_SUBJECT=Reset Password Confirmation
   MAIL_RESET_PASSWORD_MAIL_TEMPLATE_URL=file://templates/reset_password.html

   CAPTCHA_SERVICE_URL=localhost:50053

   SECURITY_READ_AUTHORITIES=manager,employee
   SECURITY_WRITE_AUTHORITIES=admin
   SECURITY_DEFAULT_USERNAME=simple@auth.org
   SECURITY_DEFAULT_PASSWORD='$2a$10$gRKMsjTON2A4b5PDIgjej.EZPvzVaKRj52Mug/9bfQBzAYmVF0Cae'
   SECURITY_TOKEN_ISSUER=simple
   SECURITY_ACCESS_TOKEN_EXPIRES_IN=30
   SECURITY_ACCESS_TOKEN_JWK_EXPIRES_IN=720
   SECURITY_REFRESH_TOKEN_EXPIRES_IN=10080
   SECURITY_REFRESH_TOKEN_JWK_EXPIRES_IN=20160
   SECURITY_CONTENT_TOKEN_EXPIRES_IN=10080
   SECURITY_CONTENT_TOKEN_JWK_EXPIRES_IN=20160

   CORS_ALLOWED_ORIGINS=http://localhost,http://localhost:3000
   CORS_ALLOWED_METHODS=GET,POST,PUT,PATCH,DELETE
   CORS_ALLOWED_HEADERS=Origin,Content-Type,Accept,Authorization
   CORS_EXPOSED_HEADERS=Content-length
   CORS_ALLOW_CREDENTIALS=true
   CORS_MAX_AGE=12

   APP_CONFIRMATION_WEB_URL=http://localhost:3000
   APP_CONFIRMATION_PATH=/confirm?token=
   APP_SIGN_UP_MAIL_CONFIRMATION=true
   APP_PASSWORD_CHARACTERS=abcdefghijklmnopqrstuvwxyz0123456789
   APP_PASSWORD_LENGTH=8
   ```

3. **Build and start the service** from the project root. Database migrations run at startup.

   ```bash
   make build
   ./bin/auth-service
   ```

## environment variables

All variables are required unless marked optional.

| Name                                  | Example                                                        | Description                                                                          |
|:--------------------------------------|:---------------------------------------------------------------|:-------------------------------------------------------------------------------------|
| PROD                                  | false                                                          | Production mode flag - log level is switched from debug to info                      |
| GRPC_ADDRESS                          | :50052                                                         | Service gRPC port                                                                    |
| HTTP_ADDRESS                          | :8080                                                          | Service HTTP port                                                                    |
| CONTEXT_PATH                          | /api                                                           | REST API context path                                                                |
|                                       |                                                                |                                                                                      |
| DB_URL                                | localhost:5432/app                                             | PostgreSQL host, port and database                                                   |
| DB_USER                               | app                                                            | Database user                                                                        |
| DB_PASSWORD                           | app                                                            | Database password                                                                    |
| DB_MAX_CONNECTIONS                    | 5                                                              | Maximum connections in the pool                                                      |
| DB_MIN_CONNECTIONS                    | 2                                                              | Minimum connections in the pool                                                      |
| DB_MIGRATIONS_URL                     | file://migrations                                              | Location of the database migrations                                                  |
|                                       |                                                                |                                                                                      |
| MAIL_HOST                             | localhost                                                      | SMTP host                                                                            |
| MAIL_PORT                             | 1025                                                           | SMTP port                                                                            |
| MAIL_USER                             | app@auth.org                                                   | Sender address, and the SMTP user when authentication is enabled                     |
| MAIL_PASSWORD                         | changeme                                                       | Optional. SMTP password, needed when authentication is enabled                       |
| MAIL_AUTH_ENABLED                     | false                                                          | Enables SMTP authentication                                                          |
| MAIL_TLS_ENABLED                      | false                                                          | Connects over TLS from the start; otherwise STARTTLS is used if the server offers it |
| MAIL_SIGN_UP_MAIL_SUBJECT             | Sign Up Confirmation                                           | Subject of the sign-up mail                                                          |
| MAIL_SIGN_UP_MAIL_TEMPLATE_URL        | file://templates/sign_up.html                                  | Template of the sign-up mail                                                         |
| MAIL_RESET_PASSWORD_MAIL_SUBJECT      | Reset Password Confirmation                                    | Subject of the password reset mail                                                   |
| MAIL_RESET_PASSWORD_MAIL_TEMPLATE_URL | file://templates/reset_password.html                           | Template of the password reset mail                                                  |
|                                       |                                                                |                                                                                      |
| CAPTCHA_SERVICE_URL                   | localhost:50053                                                | gRPC address of captcha-service, `host:port`                                         |
|                                       |                                                                |                                                                                      |
| SECURITY_READ_AUTHORITIES             | manager,employee                                               | Authorities allowed to read attributes, authorities and users                        |
| SECURITY_WRITE_AUTHORITIES            | admin                                                          | Authorities allowed to read and change them                                          |
| SECURITY_DEFAULT_USERNAME             | simple@auth.org                                                | Email of the user created in an empty database                                       |
| SECURITY_DEFAULT_PASSWORD             | `$2a$10$gRKMsjTON2A4b5PDIgjej.EZPvzVaKRj52Mug/9bfQBzAYmVF0Cae` | Bcrypt hash of that user's password                                                  |
| SECURITY_TOKEN_ISSUER                 | simple                                                         | Token issuer                                                                         |
| SECURITY_ACCESS_TOKEN_EXPIRES_IN      | 30                                                             | Access token expiration time in minutes                                              |
| SECURITY_ACCESS_TOKEN_JWK_EXPIRES_IN  | 720                                                            | Access token signing key expiration time in minutes                                  |
| SECURITY_REFRESH_TOKEN_EXPIRES_IN     | 10080                                                          | Refresh token expiration time in minutes                                             |
| SECURITY_REFRESH_TOKEN_JWK_EXPIRES_IN | 20160                                                          | Refresh token signing key expiration time in minutes                                 |
| SECURITY_CONTENT_TOKEN_EXPIRES_IN     | 10080                                                          | Confirmation token expiration time in minutes                                        |
| SECURITY_CONTENT_TOKEN_JWK_EXPIRES_IN | 20160                                                          | Confirmation token signing key expiration time in minutes                            |
|                                       |                                                                |                                                                                      |
| CORS_ALLOWED_ORIGINS                  | http://localhost,http://localhost:3000                         | Allowed origins for CORS                                                             |
| CORS_ALLOWED_METHODS                  | GET,POST,PUT,PATCH,DELETE                                      | Allowed HTTP methods                                                                 |
| CORS_ALLOWED_HEADERS                  | Origin,Content-Type,Accept,Authorization                       | Allowed HTTP headers                                                                 |
| CORS_EXPOSED_HEADERS                  | Content-length                                                 | Exposed headers in CORS                                                              |
| CORS_ALLOW_CREDENTIALS                | true                                                           | Whether credentials are allowed in CORS                                              |
| CORS_MAX_AGE                          | 12                                                             | Max age (in hours) for CORS preflight response caching                               |
|                                       |                                                                |                                                                                      |
| APP_CONFIRMATION_WEB_URL              | http://localhost:3000                                          | Web application that opens the links from mails                                      |
| APP_CONFIRMATION_PATH                 | /confirm?token=                                                | Path in that application, the token is appended to it                                |
| APP_SIGN_UP_MAIL_CONFIRMATION         | true                                                           | Enables sign-up confirmation mails                                                   |
| APP_PASSWORD_CHARACTERS               | abcdefghijklmnopqrstuvwxyz0123456789                           | Characters used in generated passwords                                               |
| APP_PASSWORD_LENGTH                   | 8                                                              | Generated password length                                                            |
| APP_MANDATORY_USER_ATTRIBUTES         | language=en,theme=light                                        | Optional. Attributes every new user gets, with their default values                  |
| APP_MANDATORY_USER_AUTHORITIES        | customer                                                       | Optional. Authorities every new user gets; they must exist                           |
