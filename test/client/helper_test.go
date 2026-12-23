package client_test

import (
	"context"
	"log"
	"os"
	"testing"

	tst "github.com/janobono/auth-service/test"
)

var (
	mailPitContainer *tst.MailpitContainer
)

func TestMain(m *testing.M) {
	ctx := context.Background()

	mailPit, err := tst.StartMailpit(ctx)
	if err != nil {
		log.Fatalf("could not start Mailpit: %v", err)
	}
	mailPitContainer = mailPit

	code := m.Run()

	_ = mailPitContainer.Container.Terminate(ctx)
	os.Exit(code)
}
