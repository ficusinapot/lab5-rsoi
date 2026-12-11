// Package testauth issues ephemeral tokens for HTTP tests.
package testauth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/samber/oops"
	"lab2/platform/auth"
)

const (
	issuer   = "http://127.0.0.1:8081/realms/lab5"
	audience = "https://hotels-booking.lab5/api"
)

var signingKey = sync.OnceValues(func() (*rsa.PrivateKey, error) {
	return rsa.GenerateKey(rand.Reader, 2048)
})

var recoveryKeys = sync.OnceValues(func() (ed25519.PrivateKey, error) {
	_, private, err := ed25519.GenerateKey(rand.Reader)
	return private, oops.Wrap(err)
})

func Config(t testing.TB) auth.Config {
	t.Helper()
	rsaKey, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := recoveryKeys()
	if err != nil {
		t.Fatal(err)
	}
	userKey := jose.JSONWebKey{Key: rsaKey.Public(), KeyID: "test"}
	recoveryKey := jose.JSONWebKey{Key: recovery, KeyID: "recovery"}
	root := t.TempDir()
	write := func(name string, value any) string {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		file := filepath.Join(root, name)
		if err := os.WriteFile(file, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	return auth.Config{
		Issuer: issuer, Audience: audience,
		JWKS:         write("jwks.json", jose.JSONWebKeySet{Keys: []jose.JSONWebKey{userKey}}),
		RecoveryJWKS: write("recovery-jwks.json", jose.JSONWebKeySet{Keys: []jose.JSONWebKey{recoveryKey.Public()}}),
		RecoveryKey:  write("recovery-key.json", recoveryKey),
	}
}

func Protect(t testing.TB, h http.Handler) http.Handler {
	t.Helper()
	handler, err := auth.Protect(Config(t), false, h)
	if err != nil {
		t.Fatal(err)
	}
	return handler
}

func Token(t testing.TB, subject string, expires time.Time) string {
	t.Helper()
	return Signed(t, jwt.Claims{
		Issuer: issuer, Subject: subject, Audience: jwt.Audience{audience},
		Expiry: jwt.NewNumericDate(expires),
	})
}

func Signed(t testing.TB, claims jwt.Claims) string {
	t.Helper()
	key, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{
		Algorithm: jose.RS256, Key: jose.JSONWebKey{Key: key, KeyID: "test"},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	value, err := jwt.Signed(signer).Claims(claims).Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func Authorize(t testing.TB, r *http.Request, user string) {
	t.Helper()
	if user == "" {
		user = "test-user"
	}
	r.Header.Set("Authorization", "Bearer "+Token(t, user, time.Now().Add(time.Hour)))
}
