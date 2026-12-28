package identity

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"

	"github.com/go-jose/go-jose/v4"
)

const (
	keysLifetime   = 10 * time.Minute
	keysRetryAfter = 30 * time.Second
	keysMaxBytes   = 1 << 20
)

type issuerKeys struct {
	address string
	client  *http.Client
	now     func() time.Time

	mutex     sync.Mutex
	set       jose.JSONWebKeySet
	fetchedAt time.Time
	triedAt   time.Time
}

func (k *issuerKeys) find(ctx context.Context, id string) (*jose.JSONWebKey, error) {
	k.mutex.Lock()
	defer k.mutex.Unlock()

	known := k.set.Key(id)
	fresh := k.now().Sub(k.fetchedAt) < keysLifetime
	if len(known) > 0 && fresh {
		return &known[0], nil
	}
	if k.now().Sub(k.triedAt) >= keysRetryAfter {
		k.triedAt = k.now()
		if err := k.fetch(ctx); err != nil {
			if len(known) > 0 {
				return &known[0], nil
			}
			k.triedAt = time.Time{}
			return nil, err
		}
		known = k.set.Key(id)
	}
	if len(known) == 0 {
		return nil, nil
	}
	return &known[0], nil
}

func (k *issuerKeys) fetch(ctx context.Context) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, k.address, nil)
	if err != nil {
		return err
	}
	response, err := k.client.Do(request)
	if err != nil {
		return fmt.Errorf("fetch the signing keys: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch the signing keys: status %d", response.StatusCode)
	}
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(io.LimitReader(response.Body, keysMaxBytes)).Decode(&set); err != nil {
		return fmt.Errorf("read the signing keys: %w", err)
	}
	k.set, k.fetchedAt = set, k.now()
	return nil
}
