package tst

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/janobono/auth-service/internal/config"
	"github.com/moby/moby/api/types/network"
	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	rootDir string
	once    sync.Once
)

func RootDir() string {
	once.Do(func() {
		out, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}").Output()
		if err != nil {
			panic("cannot determine module root: " + err.Error())
		}
		rootDir = strings.TrimSpace(string(out))
	})

	return rootDir
}

type PostgresContainer struct {
	Container tc.Container
	DbConfig  *config.DbConfig
}

func StartPostgresContainer(ctx context.Context) (*PostgresContainer, error) {
	req := tc.ContainerRequest{
		Image:        "public.ecr.aws/docker/library/postgres:alpine",
		ExposedPorts: []string{"5432/tcp"},
		Env: map[string]string{
			"POSTGRES_PASSWORD": "app",
			"POSTGRES_USER":     "app",
			"POSTGRES_DB":       "app",
		},
		WaitingFor: wait.ForAll(
			wait.ForListeningPort("5432/tcp"),
			// The postgres image logs this line twice: once for the temporary server used
			// during initdb, and again once the real server is up after the restart.
			wait.ForLog("database system is ready to accept connections").WithOccurrence(2),
		).WithDeadline(45 * time.Second),
	}

	postgres, err := tc.GenericContainer(ctx, tc.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		return nil, err
	}

	host, err := postgres.Host(ctx)
	if err != nil {
		return nil, err
	}
	p, err := postgres.MappedPort(ctx, "5432")
	if err != nil {
		return nil, err
	}

	rootDir = RootDir()

	return &PostgresContainer{
		Container: postgres,
		DbConfig: &config.DbConfig{
			Url:            fmt.Sprintf("%s:%s/app", host, p.Port()),
			User:           "app",
			Password:       "app",
			MaxConnections: 5,
			MinConnections: 2,
			MigrationsUrl:  fmt.Sprintf("file://%s/migrations", rootDir),
		},
	}, nil
}

func ResetDB(t *testing.T, dbConfig *config.DbConfig) {
	t.Helper()

	if dbConfig == nil {
		t.Fatalf("testDbCfg is nil, TestMain probably did not initialize it")
	}

	dsn := fmt.Sprintf(
		"postgres://%s:%s@%s?sslmode=disable",
		dbConfig.User,
		dbConfig.Password,
		dbConfig.Url,
	)

	m, err := migrate.New(dbConfig.MigrationsUrl, dsn)
	if err != nil {
		t.Fatalf("failed to init migrator: %v", err)
	}
	defer m.Close()

	version, dirty, err := m.Version()
	if err != nil {
		// this just means: no migrations have been applied yet
		if errors.Is(err, migrate.ErrNilVersion) {
			t.Log("DB migration state: no migration yet (treating as version=0 dirty=false)")
		} else {
			t.Fatalf("version error: %v", err)
		}
	} else {
		t.Logf("DB migration state: version=%d dirty=%v", version, dirty)

		// only try to go down if we actually have some version
		if err := m.Down(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			t.Fatalf("failed to migrate down: %v", err)
		}

		version, dirty, err = m.Version()
		if err != nil && !errors.Is(err, migrate.ErrNilVersion) {
			t.Fatalf("version error after down: %v", err)
		}
		t.Logf("DB migration state after all down: version=%v dirty=%v", version, dirty)
	}

	// Now always migrate up to latest
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		t.Fatalf("failed to migrate up: %v", err)
	}

	version, dirty, err = m.Version()
	if err != nil {
		t.Fatalf("version error after up: %v", err)
	}
	t.Logf("DB migration state after all up: version=%d dirty=%v", version, dirty)
}

type MailpitContainer struct {
	Container  tc.Container
	MailConfig *config.MailConfig
	HttpPort   *network.Port
}

func StartMailpit(ctx context.Context) (*MailpitContainer, error) {
	req := tc.ContainerRequest{
		Image:        "axllent/mailpit",
		ExposedPorts: []string{"1025/tcp", "8025/tcp"},
		WaitingFor: wait.ForHTTP("/api/v1/info").
			WithPort("8025").
			WithStartupTimeout(45 * time.Second),
	}

	c, err := tc.GenericContainer(ctx, tc.GenericContainerRequest{
		ContainerRequest: req,
		Started:          true,
	})
	if err != nil {
		return nil, err
	}

	host, err := c.Host(ctx)
	if err != nil {
		return nil, err
	}

	smtpPort, err := c.MappedPort(ctx, "1025/tcp")
	if err != nil {
		return nil, err
	}

	httpPort, err := c.MappedPort(ctx, "8025/tcp")
	if err != nil {
		return nil, err
	}

	return &MailpitContainer{
		Container: c,
		MailConfig: &config.MailConfig{
			Host:        host,
			Port:        int(smtpPort.Num()),
			User:        "",
			Password:    "",
			AuthEnabled: false,
			TlsEnabled:  false,
		},
		HttpPort: &httpPort,
	}, nil
}

type MailPitAddress struct {
	Name    string `json:"Name"`
	Address string `json:"Address"`
}

type MailPitMessage struct {
	ID      string           `json:"ID"`
	Subject string           `json:"Subject"`
	From    MailPitAddress   `json:"From"`
	To      []MailPitAddress `json:"To"`
	Cc      []MailPitAddress `json:"Cc"`
}

func MailpitBaseUrl(mailpitContainer *MailpitContainer) string {
	return fmt.Sprintf("http://%s:%s", mailpitContainer.MailConfig.Host, mailpitContainer.HttpPort.Port())
}

func CleanMailpitInbox(mailpitContainer *MailpitContainer) {
	httpc := &http.Client{Timeout: 5 * time.Second}
	defer httpc.CloseIdleConnections()

	baseUrl := MailpitBaseUrl(mailpitContainer)

	req, _ := http.NewRequest(http.MethodDelete, baseUrl+"/api/v1/messages", bytes.NewBufferString(`{}`))
	_, _ = httpc.Do(req)
}

func LatestMailpitMessage(mailpitContainer *MailpitContainer) *MailPitMessage {
	var got MailPitMessage

	httpc := &http.Client{Timeout: 5 * time.Second}
	defer httpc.CloseIdleConnections()

	baseUrl := MailpitBaseUrl(mailpitContainer)

	deadline := time.Now().Add(10 * time.Second)

	for time.Now().Before(deadline) {
		resp, err := httpc.Get(baseUrl + "/api/v1/message/latest")
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()

			if resp.StatusCode == http.StatusOK {
				_ = json.Unmarshal(body, &got)
				if got.ID != "" {
					break
				}
			}
		}
		time.Sleep(150 * time.Millisecond)
	}

	return &got
}

func LatestMailpitBody(mailpitContainer *MailpitContainer) (*http.Response, error) {
	httpc := &http.Client{Timeout: 5 * time.Second}
	defer httpc.CloseIdleConnections()

	baseUrl := MailpitBaseUrl(mailpitContainer)

	return httpc.Get(baseUrl + "/view/latest.txt")
}
