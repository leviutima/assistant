package identity

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
)

var ErrInvalidToken = errors.New("the access token is not valid")

type Verifier struct {
	keys map[string]*issuerKeys
	now  func() time.Time
}

func NewVerifier(issuers []string, client *http.Client, now func() time.Time) *Verifier {
	verifier := &Verifier{keys: map[string]*issuerKeys{}, now: now}
	for _, issuer := range issuers {
		verifier.keys[issuer] = &issuerKeys{
			address: issuer + "/protocol/openid-connect/certs", client: client, now: now,
		}
	}
	return verifier
}

type accessClaims struct {
	jwt.Claims
	ClientID     string          `json:"client_id"`
	Confirmation json.RawMessage `json:"cnf"`
}

func (v *Verifier) Verify(ctx context.Context, token string) (Principal, error) {
	parsed, err := jwt.ParseSigned(token, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil || len(parsed.Headers) != 1 || parsed.Headers[0].ExtraHeaders[jose.HeaderType] != "at+jwt" {
		return Principal{}, ErrInvalidToken
	}
	var unverified jwt.Claims
	if err := parsed.UnsafeClaimsWithoutVerification(&unverified); err != nil {
		return Principal{}, ErrInvalidToken
	}
	keys, trusted := v.keys[unverified.Issuer]
	if !trusted {
		return Principal{}, ErrInvalidToken
	}
	key, err := keys.find(ctx, parsed.Headers[0].KeyID)
	if err != nil {
		return Principal{}, err
	}
	var claims accessClaims
	if key == nil || parsed.Claims(key.Key, &claims) != nil {
		return Principal{}, ErrInvalidToken
	}
	expected := jwt.Expected{
		Issuer:      unverified.Issuer,
		AnyAudience: jwt.Audience{unverified.Issuer},
		Time:        v.now(),
	}
	if claims.Expiry == nil || claims.ValidateWithLeeway(expected, 0) != nil ||
		claims.Subject == "" || claims.ClientID == "" || claims.Confirmation != nil {
		return Principal{}, ErrInvalidToken
	}
	return Principal{Issuer: claims.Issuer, ClientID: claims.ClientID, Subject: claims.Subject}, nil
}
