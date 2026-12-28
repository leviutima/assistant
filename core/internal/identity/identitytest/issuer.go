package identitytest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

type Issuer struct {
	URL     string
	Fetches atomic.Int32
	Down    atomic.Bool
	key     *ecdsa.PrivateKey
}

type Token struct {
	Type   string
	KeyID  string
	Claims map[string]any
}

func NewIssuer(t *testing.T) *Issuer {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	issuer := &Issuer{key: key}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer.Fetches.Add(1)
		if issuer.Down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path != "/realms/home/protocol/openid-connect/certs" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{
			{Key: key.Public(), KeyID: "key-1", Algorithm: "ES256", Use: "sig"},
		}})
	}))
	t.Cleanup(server.Close)
	issuer.URL = server.URL + "/realms/home"
	return issuer
}

func (i *Issuer) Sign(t *testing.T, token Token) string {
	t.Helper()
	if token.Type == "" {
		token.Type = "at+jwt"
	}
	if token.KeyID == "" {
		token.KeyID = "key-1"
	}
	claims := map[string]any{
		"iss": i.URL, "aud": i.URL, "sub": "user-1", "client_id": "app",
		"exp": time.Now().Add(5 * time.Minute).Unix(),
	}
	for name, value := range token.Claims {
		if value == nil {
			delete(claims, name)
		} else {
			claims[name] = value
		}
	}
	signer, err := jose.NewSigner(
		jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: i.key, KeyID: token.KeyID}},
		(&jose.SignerOptions{}).WithType(jose.ContentType(token.Type)),
	)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return signed
}
