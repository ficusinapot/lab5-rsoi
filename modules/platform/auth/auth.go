package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jws"
	"github.com/lestrrat-go/jwx/v3/jwt"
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

func loadSigningKeys(filename string, algorithm jwa.SignatureAlgorithm) (jwk.Set, error) {
	document, err := jwk.ReadFile(filename)
	if err != nil {
		return nil, oops.Wrapf(err, "load JWKS")
	}
	keys := jwk.NewSet()
	for i := range document.Len() {
		key, _ := document.Key(i)
		kid, _ := key.KeyID()
		alg, _ := key.Algorithm()
		use, _ := key.KeyUsage()
		if kid == "" || (alg != nil && alg.String() != algorithm.String()) || (use != "" && use != "sig") {
			continue
		}
		var raw any
		if err := jwk.Export(key, &raw); err != nil {
			return nil, oops.Wrapf(err, "export verification key")
		}
		switch publicKey := raw.(type) {
		case *rsa.PublicKey:
			if algorithm != jwa.RS256() {
				continue
			}
			if publicKey.N.BitLen() < 2048 || publicKey.E < 3 || publicKey.E > 1<<31-1 {
				return nil, errors.New("invalid RSA public key")
			}
		case ed25519.PublicKey:
			if algorithm != jwa.EdDSA() {
				continue
			}
		default:
			continue
		}
		if _, exists := keys.LookupKeyID(kid); exists {
			return nil, errors.New("duplicate JWT key ID")
		}
		if err := key.Set(jwk.AlgorithmKey, algorithm); err != nil {
			return nil, oops.Wrapf(err, "set JWT key algorithm")
		}
		if err := keys.AddKey(key); err != nil {
			return nil, oops.Wrapf(err, "add JWT verification key")
		}
	}
	if keys.Len() == 0 {
		return nil, errors.New("JWKS has no usable signing keys")
	}
	return keys, nil
}

type verifier struct {
	keys   jwk.Set
	claims []jwt.ValidateOption
}

func newVerifier(filename string, algorithm jwa.SignatureAlgorithm, issuer, audience string) (*verifier, error) {
	keys, err := loadSigningKeys(filename, algorithm)
	if err != nil {
		return nil, err
	}
	return &verifier{
		keys: keys,
		claims: []jwt.ValidateOption{
			jwt.WithResetValidators(true), // iat is informational.
			jwt.WithValidator(jwt.IsExpirationValid()),
			jwt.WithValidator(jwt.IsNbfValid()),
			jwt.WithRequiredClaim(jwt.ExpirationKey),
			jwt.WithIssuer(issuer),
			jwt.WithAudience(audience),
		},
	}, nil
}

func (v *verifier) check(raw string) (jwt.Token, error) {
	payload, err := jws.Verify([]byte(raw), jws.WithCompact(), jws.WithKeySet(v.keys), jws.WithAlgorithmMatch(true))
	if err != nil {
		return nil, oops.Wrapf(err, "verify JWT signature")
	}
	token := jwt.New()
	if err := json.Unmarshal(payload, token); err != nil {
		return nil, oops.Wrapf(err, "decode signed JWT claims")
	}
	return token, oops.Wrapf(jwt.Validate(token, v.claims...), "validate JWT claims")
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
		if err != nil || !matchesRequest(c, r) {
			return credentials{}, false
		}
	}
	subject, _ := c.Subject()
	expires, hasExpiry := c.Expiration()
	if !validSubject(subject) || !hasExpiry {
		return credentials{}, false
	}
	return credentials{token: raw, user: subject, expires: expires}, true
}

func matchesRequest(token jwt.Token, r *http.Request) bool {
	var method, path string
	return token.Get("method", &method) == nil && token.Get("path", &path) == nil &&
		method == r.Method && path == r.URL.Path
}

func Protect(cfg Config, allowRecovery bool, next http.Handler) (http.Handler, error) {
	if cfg.Issuer == "" || cfg.Audience == "" {
		return nil, errors.New("JWT issuer and audience are required")
	}
	user, err := newVerifier(cfg.JWKS, jwa.RS256(), cfg.Issuer, cfg.Audience)
	if err != nil {
		return nil, err
	}
	var recovery *verifier
	if allowRecovery && cfg.RecoveryJWKS != "" {
		recovery, err = newVerifier(cfg.RecoveryJWKS, jwa.EdDSA(), recoveryIssuer, cfg.Audience)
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
		_, _ = io.WriteString(w, "{\"message\":\"Unauthorized\"}\n")
	}), nil
}

type Forwarder struct {
	audience string
	key      jwk.Key
}

func NewForwarder(cfg Config) (*Forwarder, error) {
	keys, err := jwk.ReadFile(cfg.RecoveryKey)
	if err != nil {
		return nil, oops.Wrapf(err, "load gateway recovery key")
	}
	if keys.Len() != 1 {
		return nil, errors.New("expected one gateway recovery key")
	}
	key, _ := keys.Key(0)
	kid, _ := key.KeyID()
	var private ed25519.PrivateKey
	if err := jwk.Export(key, &private); err != nil {
		return nil, oops.Wrapf(err, "export gateway recovery key")
	}
	if kid == "" || len(private) != ed25519.PrivateKeySize {
		return nil, errors.New("invalid gateway recovery key")
	}
	return &Forwarder{audience: cfg.Audience, key: key}, nil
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
	token, err := jwt.NewBuilder().
		Issuer(recoveryIssuer).
		Subject(user).
		Audience([]string{f.audience}).
		Expiration(now.Add(time.Minute)).
		Claim("method", req.Method).
		Claim("path", req.URL.Path).
		Build()
	if err != nil {
		return oops.Wrapf(err, "build recovery JWT")
	}
	raw, err := jwt.Sign(token, jwt.WithKey(jwa.EdDSA(), f.key))
	if err != nil {
		return oops.Wrapf(err, "sign recovery JWT")
	}
	req.Header.Set("Authorization", "Bearer "+string(raw))
	return nil
}
