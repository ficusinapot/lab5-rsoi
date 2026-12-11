package auth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwt"
	"lab2/platform/auth"
	"lab2/platform/auth/testauth"
)

func TestProtect(t *testing.T) {
	t.Parallel()
	cfg := testauth.Config(t)
	now := time.Now()
	const hotels = "/api/v1/hotels"
	const subject = "real-user"
	valid := testauth.Token(t, subject, now.Add(time.Minute))
	expires := now.Add(time.Minute)
	claims := func(issuer, audience string) *jwt.Builder {
		return jwt.NewBuilder().Issuer(issuer).Subject(subject).Audience([]string{audience})
	}
	notYetValid := testauth.Signed(t, claims(cfg.Issuer, cfg.Audience).
		Expiration(expires).NotBefore(now.Add(30*time.Second)))
	for _, tc := range []struct {
		name, path, token string
		want              int
	}{
		{"missing", hotels, "", 401},
		{"malformed", hotels, "invalid", 401},
		{"expired", hotels, testauth.Token(t, subject, now.Add(-time.Minute)), 401},
		{"expiration boundary", hotels, testauth.Token(t, subject, now), 401},
		{"missing exp", hotels, testauth.Signed(t, claims(cfg.Issuer, cfg.Audience)), 401},
		{"not valid yet", hotels, notYetValid, 401},
		{"wrong issuer", hotels, testauth.Signed(t, claims("https://wrong.invalid/", cfg.Audience).Expiration(expires)), 401},
		{"wrong audience", hotels, testauth.Signed(t, claims(cfg.Issuer, "wrong").Expiration(expires)), 401},
		{"wrong signature", hotels, valid[:strings.LastIndexByte(valid, '.')] + ".AAAA", 401},
		{"valid", hotels, valid, 204},
		{"requires token outside API too", "/manage/health", "", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			handler, err := auth.Protect(cfg, false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.token != "" && auth.User(r.Context()) != subject {
					t.Error("JWT subject was not propagated")
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			if tc.token != "" {
				req.Header.Set("Authorization", "Bearer "+tc.token)
			}
			req.Header.Set("X-User-Name", "spoofed")
			out := httptest.NewRecorder()
			handler.ServeHTTP(out, req)
			if out.Code != tc.want {
				t.Fatalf("got %d, want %d", out.Code, tc.want)
			}
		})
	}
}

func TestForwardingAndRecovery(t *testing.T) {
	t.Parallel()
	cfg := testauth.Config(t)
	forwarder, err := auth.NewForwarder(cfg)
	if err != nil {
		t.Fatal(err)
	}
	downstream, err := auth.Protect(cfg, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth.User(r.Context()) != "booking-owner" {
			t.Error("lost JWT subject")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	if err != nil {
		t.Fatal(err)
	}
	inbound := httptest.NewRequest(http.MethodDelete, "/api/v1/reservations/id", nil)
	testauth.Authorize(t, inbound, "booking-owner")
	const path = "/api/v1/reservations/id"
	gateway, err := auth.Protect(cfg, false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstream := httptest.NewRequestWithContext(r.Context(), r.Method, path, nil)
		if err := forwarder.Authorize(upstream); err != nil {
			t.Error(err)
			return
		}
		if upstream.Header.Get("Authorization") != inbound.Header.Get("Authorization") {
			t.Error("JWT changed")
		}
		downstream.ServeHTTP(w, upstream)
	}))
	if err != nil {
		t.Fatal(err)
	}
	out := httptest.NewRecorder()
	gateway.ServeHTTP(out, inbound)
	if out.Code != http.StatusNoContent {
		t.Fatal(out.Code)
	}

	retry := httptest.NewRequestWithContext(auth.WithRecovery(t.Context(), "booking-owner"), http.MethodDelete, path, nil)
	if err := forwarder.Authorize(retry); err != nil {
		t.Fatal(err)
	}
	out = httptest.NewRecorder()
	downstream.ServeHTTP(out, retry)
	if out.Code != http.StatusNoContent {
		t.Fatal(out.Code)
	}
	out = httptest.NewRecorder()
	gateway.ServeHTTP(out, retry)
	if out.Code != http.StatusUnauthorized {
		t.Fatal(out.Code)
	}
	retry.Method = http.MethodGet
	out = httptest.NewRecorder()
	downstream.ServeHTTP(out, retry)
	if out.Code != http.StatusUnauthorized {
		t.Fatal(out.Code)
	}
	retry.Method = http.MethodDelete
	retry.URL.Path = "/api/v1/reservations/other"
	out = httptest.NewRecorder()
	downstream.ServeHTTP(out, retry)
	if out.Code != http.StatusUnauthorized {
		t.Fatal(out.Code)
	}
}
