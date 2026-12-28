package identity_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"assistant/internal/identity"
	"assistant/internal/identity/identitytest"
)

func TestAcceptsATokenOfATrustedRealm(t *testing.T) {
	issuer := identitytest.NewIssuer(t)
	verifier := identity.NewVerifier([]string{issuer.URL}, http.DefaultClient, time.Now)
	want := identity.Principal{Issuer: issuer.URL, ClientID: "app", Subject: "user-1"}

	for range 3 {
		got, err := verifier.Verify(context.Background(), issuer.Sign(t, identitytest.Token{}))
		if err != nil || got != want {
			t.Fatalf("got %+v, %v", got, err)
		}
	}
	if fetches := issuer.Fetches.Load(); fetches != 1 {
		t.Errorf("the keys were fetched %d times", fetches)
	}
}

func TestRefusesEveryOtherToken(t *testing.T) {
	issuer, stranger := identitytest.NewIssuer(t), identitytest.NewIssuer(t)
	verifier := identity.NewVerifier([]string{issuer.URL}, http.DefaultClient, time.Now)

	cases := map[string]string{
		"not a token":     "abc",
		"unknown realm":   stranger.Sign(t, identitytest.Token{}),
		"wrong signature": stranger.Sign(t, identitytest.Token{Claims: map[string]any{"iss": issuer.URL, "aud": issuer.URL}}),
		"id token":        issuer.Sign(t, identitytest.Token{Type: "JWT"}),
		"unknown key":     issuer.Sign(t, identitytest.Token{KeyID: "key-2"}),
		"expired":         issuer.Sign(t, identitytest.Token{Claims: map[string]any{"exp": time.Now().Add(-time.Second).Unix()}}),
		"never expires":   issuer.Sign(t, identitytest.Token{Claims: map[string]any{"exp": nil}}),
		"other audience":  issuer.Sign(t, identitytest.Token{Claims: map[string]any{"aud": "other"}}),
		"without client":  issuer.Sign(t, identitytest.Token{Claims: map[string]any{"client_id": nil}}),
		"without subject": issuer.Sign(t, identitytest.Token{Claims: map[string]any{"sub": nil}}),
		"bound to a key":  issuer.Sign(t, identitytest.Token{Claims: map[string]any{"cnf": map[string]string{"jkt": "x"}}}),
	}
	for name, token := range cases {
		if _, err := verifier.Verify(context.Background(), token); !errors.Is(err, identity.ErrInvalidToken) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestTellsAnUnreachableRealmFromABadToken(t *testing.T) {
	issuer := identitytest.NewIssuer(t)
	issuer.Down.Store(true)
	verifier := identity.NewVerifier([]string{issuer.URL}, http.DefaultClient, time.Now)
	token := issuer.Sign(t, identitytest.Token{})

	if _, err := verifier.Verify(context.Background(), token); err == nil || errors.Is(err, identity.ErrInvalidToken) {
		t.Fatalf("got %v", err)
	}
	issuer.Down.Store(false)
	if _, err := verifier.Verify(context.Background(), token); err != nil {
		t.Fatalf("did not recover: %v", err)
	}
}

func TestKeepsKnownKeysWhileTheRealmIsDown(t *testing.T) {
	issuer := identitytest.NewIssuer(t)
	now := time.Now()
	verifier := identity.NewVerifier([]string{issuer.URL}, http.DefaultClient, func() time.Time { return now })
	token := issuer.Sign(t, identitytest.Token{Claims: map[string]any{"exp": now.Add(time.Hour).Unix()}})
	if _, err := verifier.Verify(context.Background(), token); err != nil {
		t.Fatal(err)
	}
	issuer.Down.Store(true)
	now = now.Add(20 * time.Minute)
	if _, err := verifier.Verify(context.Background(), token); err != nil {
		t.Fatal(err)
	}
}

func TestIdentifiesWhoIsCalling(t *testing.T) {
	owner := identity.Principal{Issuer: "https://id/home", ClientID: "app", Subject: "user-1"}
	access := identity.Access{
		Owners:   []identity.Principal{owner},
		Services: map[string]identity.ServiceClient{"life-hub": {Issuer: "https://id/home", ClientID: "events"}},
	}
	if caller, known := access.Identify(owner); !known || !caller.Owner {
		t.Errorf("owner: %+v", caller)
	}
	service := identity.Principal{Issuer: "https://id/home", ClientID: "events", Subject: "x"}
	if caller, known := access.Identify(service); !known || caller.Owner || caller.Service != "life-hub" {
		t.Errorf("service: %+v", caller)
	}
	for _, other := range []identity.Principal{
		{Issuer: "https://id/home", ClientID: "app", Subject: "user-2"},
		{Issuer: "https://id/other", ClientID: "app", Subject: "user-1"},
		{Issuer: "https://id/other", ClientID: "events", Subject: "x"},
	} {
		if caller, known := access.Identify(other); known {
			t.Errorf("%+v was accepted as %+v", other, caller)
		}
	}
}
