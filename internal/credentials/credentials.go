// Package credentials stores secrets in the operating system's credential
// store. There is no fallback: without a store, passwords are not saved.
package credentials

import (
	"errors"
	"time"

	"github.com/zalando/go-keyring"

	"dbnyawit/internal/domain"
)

const service = "DBNyawit"

type Store struct{}

// The Secret Service may wait for the user to unlock it.
func limited(d time.Duration, f func() error) error {
	ch := make(chan error, 1)
	go func() { ch <- f() }()
	select {
	case err := <-ch:
		return err
	case <-time.After(d):
		return errors.New("the credential store did not respond")
	}
}

// Available checks that the store answers.
func (Store) Available() bool {
	err := limited(3*time.Second, func() error { _, err := keyring.Get(service, "availability-probe"); return err })
	return err == nil || errors.Is(err, keyring.ErrNotFound)
}

func (Store) Set(id, secret string) error {
	if err := limited(60*time.Second, func() error { return keyring.Set(service, id, secret) }); err != nil {
		return domain.WrapError(domain.CodeUnsupported, err, "The password could not be saved because the system credential store is not available. You will be asked for it each session.")
	}
	return nil
}

// Get returns ok=false when nothing is stored or the store is unavailable.
func (Store) Get(id string) (secret string, ok bool) {
	err := limited(60*time.Second, func() error {
		s, err := keyring.Get(service, id)
		if err == nil {
			secret = s
		}
		return err
	})
	if err != nil {
		return "", false
	}
	return secret, true
}

func (Store) Delete(id string) error {
	err := limited(60*time.Second, func() error { return keyring.Delete(service, id) })
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}
