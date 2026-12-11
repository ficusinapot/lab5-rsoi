package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/samber/oops"
)

const recoveryIssuer = "urn:hotels:gateway:recovery"

type Config struct {
	Issuer       string `mapstructure:"issuer"`
	Audience     string `mapstructure:"audience"`
	JWKS         string `mapstructure:"jwks"`
	RecoveryJWKS string `mapstructure:"recovery_jwks"`
	RecoveryKey  string `mapstructure:"recovery_key"`
}

type credentials struct {
	token, user string
	expires     time.Time
}
type (
	identityKey struct{}
	recoveryKey struct{}
)

func User(ctx context.Context) string {
	identity, _ := ctx.Value(identityKey{}).(credentials)
	return identity.user
}

func WithRecovery(ctx context.Context, user string) context.Context {
	return context.WithValue(ctx, recoveryKey{}, user)
}

type claims struct {
	jwt.Claims
	Method string `json:"method,omitempty"`
	Path   string `json:"path,omitempty"`
}

func readJSON(filename string, value any) error {
	//nolint:gosec // The filename comes from service configuration, never the request.
	data, err := os.ReadFile(filename)
	if err != nil {
		return oops.Wrapf(err, "read JWT key file")
	}
	return oops.Wrapf(json.Unmarshal(data, value), "decode JWT key file")
}

func loadKeys(filename string, algorithm jose.SignatureAlgorithm) (map[string]any, error) {
	var document jose.JSONWebKeySet
	if err := readJSON(filename, &document); err != nil {
		return nil, err
	}
	keys := make(map[string]any)
	for _, key := range document.Keys {
		if key.KeyID == "" || (key.Algorithm != "" && key.Algorithm != string(algorithm)) ||
			(key.Use != "" && key.Use != "sig") {
			continue
		}
		switch publicKey := key.Key.(type) {
		case *rsa.PublicKey:
			if algorithm != jose.RS256 {
				continue
			}
			if publicKey.N.BitLen() < 2048 || publicKey.E < 3 || publicKey.E > 1<<31-1 {
				return nil, errors.New("invalid RSA public key")
			}
		case ed25519.PublicKey:
			if algorithm != jose.EdDSA {
				continue
			}
		default:
			continue
		}
		if _, exists := keys[key.KeyID]; exists {
			return nil, errors.New("duplicate JWT key ID")
		}
		keys[key.KeyID] = key.Key
	}
	if len(keys) == 0 {
		return nil, errors.New("JWKS has no usable signing keys")
	}
	return keys, nil
}

type verifier struct {
	keys      map[string]any
	algorithm jose.SignatureAlgorithm
	expected  jwt.Expected
}

func newVerifier(filename string, algorithm jose.SignatureAlgorithm, issuer, audience string) (*verifier, error) {
	keys, err := loadKeys(filename, algorithm)
	if err != nil {
		return nil, err
	}
	return &verifier{
		keys: keys, algorithm: algorithm,
		expected: jwt.Expected{Issuer: issuer, AnyAudience: jwt.Audience{audience}},
	}, nil
}

func (v *verifier) check(raw string) (*claims, error) {
	token, err := jwt.ParseSigned(raw, []jose.SignatureAlgorithm{v.algorithm})
	if err != nil {
		return nil, oops.Wrapf(err, "parse JWT")
	}
	key, ok := v.keys[token.Headers[0].KeyID]
	if !ok {
		return nil, errors.New("unknown JWT key ID")
	}
	var result claims
	if err := token.Claims(key, &result); err != nil {
		return nil, oops.Wrapf(err, "verify JWT signature")
	}
	now := time.Now()
	if result.Expiry == nil || !now.Before(result.Expiry.Time()) {
		return nil, errors.New("missing or expired JWT expiration")
	}
	registered := result.Claims
	registered.IssuedAt = nil // The existing token policy validates exp and nbf; iat is informational.
	if err := registered.ValidateWithLeeway(v.expected.WithTime(now), 0); err != nil {
		return nil, oops.Wrapf(err, "validate JWT claims")
	}
	if !validSubject(result.Subject) {
		return nil, errors.New("invalid JWT subject")
	}
	return &result, nil
}

func validSubject(subject string) bool {
	return subject != "" && strings.TrimSpace(subject) == subject && utf8.RuneCountInString(subject) <= 80
}

func authenticate(r *http.Request, user, recovery *verifier) (credentials, bool) {
	headers := r.Header.Values("Authorization")
	if len(headers) != 1 {
		return credentials{}, false
	}
	fields := strings.Fields(headers[0])
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") {
		return credentials{}, false
	}
	raw := fields[1]
	c, err := user.check(raw)
	if err != nil {
		if recovery == nil {
			return credentials{}, false
		}
		c, err = recovery.check(raw)
		if err != nil || c.Method != r.Method || c.Path != r.URL.Path {
			return credentials{}, false
		}
	}
	return credentials{token: raw, user: c.Subject, expires: c.Expiry.Time()}, true
}

func Protect(cfg Config, allowRecovery bool, next http.Handler) (http.Handler, error) {
	if cfg.Issuer == "" || cfg.Audience == "" {
		return nil, errors.New("JWT issuer and audience are required")
	}
	user, err := newVerifier(cfg.JWKS, jose.RS256, cfg.Issuer, cfg.Audience)
	if err != nil {
		return nil, err
	}
	var recovery *verifier
	if allowRecovery && cfg.RecoveryJWKS != "" {
		recovery, err = newVerifier(cfg.RecoveryJWKS, jose.EdDSA, recoveryIssuer, cfg.Audience)
		if err != nil {
			return nil, err
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if identity, ok := authenticate(r, user, recovery); ok {
			ctx := context.WithValue(r.Context(), identityKey{}, identity)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		w.Header().Set("WWW-Authenticate", "Bearer")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte("{\"message\":\"Unauthorized\"}\n"))
	}), nil
}

type Forwarder struct {
	audience string
	signer   jose.Signer
}

func NewForwarder(cfg Config) (*Forwarder, error) {
	var key jose.JSONWebKey
	if err := readJSON(cfg.RecoveryKey, &key); err != nil {
		return nil, err
	}
	if _, ok := key.Key.(ed25519.PrivateKey); !ok || key.KeyID == "" {
		return nil, errors.New("invalid gateway recovery key")
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.EdDSA, Key: key}, nil)
	if err != nil {
		return nil, oops.Wrapf(err, "initialize JWT recovery signer")
	}
	return &Forwarder{audience: cfg.Audience, signer: signer}, nil
}

func (f *Forwarder) Authorize(req *http.Request) error {
	ctx := req.Context()
	identity, _ := ctx.Value(identityKey{}).(credentials)
	now := time.Now()
	if identity.token != "" && now.Before(identity.expires) {
		req.Header.Set("Authorization", "Bearer "+identity.token)
		return nil
	}
	user, _ := ctx.Value(recoveryKey{}).(string)
	if !validSubject(user) {
		return errors.New("no JWT available for upstream request")
	}
	c := claims{
		Issuer: recoveryIssuer, Subject: user, Audience: jwt.Audience{f.audience},
		Expiry: jwt.NewNumericDate(now.Add(time.Minute)),
		Method: req.Method, Path: req.URL.Path,
	}
	raw, err := jwt.Signed(f.signer).Claims(c).Serialize()
	if err != nil {
		return oops.Wrapf(err, "sign recovery JWT")
	}
	req.Header.Set("Authorization", "Bearer "+raw)
	return nil
}
