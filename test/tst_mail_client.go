package tst

import (
	"context"
	"sync"

	"github.com/janobono/auth-service/internal/client"
)

var _ client.MailClient = (*TstMailClient)(nil)

type TstMailClient struct {
	rw       sync.RWMutex
	lastMail client.MailData
	count    int
	err      error
}

func (t *TstMailClient) SendEmail(_ context.Context, _ string, data *client.MailData) error {
	t.rw.Lock()
	defer t.rw.Unlock()
	t.lastMail = *data
	t.count++
	return t.err
}

func (t *TstMailClient) LastEmail() client.MailData {
	t.rw.RLock()
	defer t.rw.RUnlock()
	return t.lastMail
}

func (t *TstMailClient) Reset() {
	t.rw.Lock()
	defer t.rw.Unlock()
	t.lastMail = client.MailData{}
	t.count = 0
	t.err = nil
}

func (t *TstMailClient) SendCount() int {
	t.rw.RLock()
	defer t.rw.RUnlock()
	return t.count
}

func (t *TstMailClient) SetError(err error) {
	t.rw.Lock()
	defer t.rw.Unlock()
	t.err = err
}
