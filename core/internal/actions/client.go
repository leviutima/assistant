package actions

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var (
	ErrUnavailable = errors.New("the service did not answer")
	ErrUncertain   = errors.New("the service may have received the request")
	ErrRefused     = errors.New("the service refused the request")
)

const (
	maxAnswer    = 1 << 20
	expiryMargin = 30 * time.Second
	patience     = 12 * time.Second
)

type Credentials struct {
	Issuer   string
	ClientID string
	Secret   string
}

type Call struct {
	RequestID string            `json:"requestId"`
	Values    map[string]string `json:"values"`
	Confirmed bool              `json:"confirmed"`
	Today     string            `json:"today"`
	TimeZone  string            `json:"timeZone"`
}

type Item struct {
	Title  string `json:"title"`
	Detail string `json:"detail"`
	Done   bool   `json:"done"`
}

type Choice struct {
	Label  string            `json:"label"`
	Values map[string]string `json:"values"`
}

type Result struct {
	Situation string            `json:"situation"`
	Values    map[string]string `json:"values"`
	NotFound  bool              `json:"notFound"`
	Confirm   bool              `json:"confirm"`
	Items     []Item            `json:"items"`
	Choices   []Choice          `json:"choices"`
	Undo      bool              `json:"undo"`
}

type Client struct {
	addresses   map[string]string
	credentials Credentials
	http        *http.Client
	now         func() time.Time

	mutex   sync.Mutex
	token   string
	expires time.Time
}

func NewClient(addresses map[string]string, credentials Credentials, transport *http.Client, now func() time.Time) *Client {
	return &Client{addresses: addresses, credentials: credentials, http: transport, now: now}
}

func (c *Client) Reaches(service string) bool { return c.addresses[service] != "" }

func (c *Client) Run(ctx context.Context, service, skill string, call Call) (Result, error) {
	return c.insist(ctx, service, "/assistant/skills/"+url.PathEscape(skill), call)
}

func (c *Client) Undo(ctx context.Context, service, requestID string) (Result, error) {
	return c.insist(ctx, service, "/assistant/requests/"+url.PathEscape(requestID)+"/undo", struct{}{})
}

func (c *Client) insist(ctx context.Context, service, path string, body any) (Result, error) {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	result, err := c.send(ctx, service, path, body)
	if errors.Is(err, ErrUncertain) && ctx.Err() == nil {
		return c.send(ctx, service, path, body)
	}
	return result, err
}

func (c *Client) send(ctx context.Context, service, path string, body any) (Result, error) {
	address := c.addresses[service]
	if address == "" {
		return Result{}, ErrUnavailable
	}
	content, err := json.Marshal(body)
	if err != nil {
		return Result{}, err
	}
	for attempt := 0; ; attempt++ {
		token, err := c.accessToken(ctx)
		if err != nil {
			return Result{}, fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		status, answer, err := c.post(ctx, address+path, "application/json", bytes.NewReader(content), token)
		if err != nil {
			return Result{}, err
		}
		if status == http.StatusUnauthorized && attempt == 0 {
			c.forget(token)
			continue
		}
		switch {
		case status == http.StatusBadGateway || status == http.StatusServiceUnavailable:
			return Result{}, fmt.Errorf("%w: status %d", ErrUnavailable, status)
		case status >= 500:
			return Result{}, fmt.Errorf("%w: status %d", ErrUncertain, status)
		case status != http.StatusOK:
			return Result{}, fmt.Errorf("%w: status %d", ErrRefused, status)
		}
		var result Result
		if err := json.Unmarshal(answer, &result); err != nil || result.Situation == "" {
			return Result{}, fmt.Errorf("%w: unexpected answer", ErrUncertain)
		}
		return result, nil
	}
}

func (c *Client) post(ctx context.Context, address, kind string, body io.Reader, token string) (int, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, body)
	if err != nil {
		return 0, nil, err
	}
	request.Header.Set("Content-Type", kind)
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		var failure *url.Error
		if errors.As(err, &failure) && failure.Timeout() {
			return 0, nil, fmt.Errorf("%w: %w", ErrUncertain, err)
		}
		return 0, nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	if err != nil {
		return 0, nil, fmt.Errorf("%w: %w", ErrUncertain, err)
	}
	return response.StatusCode, answer, nil
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.token != "" && c.now().Before(c.expires) {
		return c.token, nil
	}
	form := url.Values{
		"grant_type": {"client_credentials"}, "client_id": {c.credentials.ClientID}, "client_secret": {c.credentials.Secret},
	}
	status, answer, err := c.post(ctx, c.credentials.Issuer+"/protocol/openid-connect/token",
		"application/x-www-form-urlencoded", strings.NewReader(form.Encode()), "")
	if err != nil {
		return "", err
	}
	var granted struct {
		Token   string `json:"access_token"`
		Seconds int    `json:"expires_in"`
	}
	if status != http.StatusOK || json.Unmarshal(answer, &granted) != nil || granted.Token == "" {
		return "", fmt.Errorf("Gatehouse gave no token: status %d", status)
	}
	c.token = granted.Token
	c.expires = c.now().Add(max(time.Duration(granted.Seconds)*time.Second-expiryMargin, 5*time.Second))
	return c.token, nil
}

func (c *Client) forget(token string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.token == token {
		c.token = ""
	}
}
