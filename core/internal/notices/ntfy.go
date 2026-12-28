package notices

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type Ntfy struct {
	address string
	topic   string
	client  *http.Client
}

func NewNtfy(address, topic string, client *http.Client) *Ntfy {
	return &Ntfy{address: address, topic: topic, client: client}
}

func (n *Ntfy) Push(ctx context.Context, text string, priority int) error {
	body, err := json.Marshal(map[string]any{
		"topic": n.topic, "title": "Argos", "message": text, "priority": priority, "click": "argos://",
	})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, n.address, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := n.client.Do(request)
	if err != nil {
		return fmt.Errorf("the notification service did not answer")
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode >= 300 {
		return fmt.Errorf("the notification service answered %d", response.StatusCode)
	}
	return nil
}
