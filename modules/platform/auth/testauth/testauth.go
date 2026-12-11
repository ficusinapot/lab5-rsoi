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

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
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
	userKeys := jwk.NewSet()
	if err := userKeys.AddKey(testKey(t, rsaKey.Public(), "test")); err != nil {
		t.Fatal(err)
	}
	recoveryKey := testKey(t, recovery, "recovery")
	recoveryPublic, err := recoveryKey.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	recoveryJWKS := jwk.NewSet()
	if err := recoveryJWKS.AddKey(recoveryPublic); err != nil {
		t.Fatal(err)
	}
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
		JWKS:         write("jwks.json", userKeys),
		RecoveryJWKS: write("recovery-jwks.json", recoveryJWKS),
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
	return Signed(t, jwt.NewBuilder().Issuer(issuer).Subject(subject).Audience([]string{audience}).Expiration(expires))
}

func testKey(t testing.TB, raw any, kid string) jwk.Key {
	t.Helper()
	key, err := jwk.Import(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := key.Set(jwk.KeyIDKey, kid); err != nil {
		t.Fatal(err)
	}
	return key
}

func Signed(t testing.TB, builder *jwt.Builder) string {
	t.Helper()
	key, err := signingKey()
	if err != nil {
		t.Fatal(err)
	}
	token, err := builder.Build()
	if err != nil {
		t.Fatal(err)
	}
	value, err := jwt.Sign(token, jwt.WithKey(jwa.RS256(), testKey(t, key, "test")))
	if err != nil {
		t.Fatal(err)
	}
	return string(value)
}

func Authorize(t testing.TB, r *http.Request, user string) {
	t.Helper()
	if user == "" {
		user = "test-user"
	}
	r.Header.Set("Authorization", "Bearer "+Token(t, user, time.Now().Add(time.Hour)))
}
