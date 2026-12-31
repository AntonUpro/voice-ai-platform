package identity_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	app "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/application"
	"github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/domain"
	transport "github.com/AntonUpro/voice-ai-platform/services/platform/internal/identity/transport/grpc"
	mail "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/application"
	message "github.com/AntonUpro/voice-ai-platform/services/platform/internal/mail/domain"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
)

func TestPasswords(t *testing.T) {
	const leaked = "синтетический пример утечки"
	list, err := domain.ReadBlocklist(strings.NewReader(fmt.Sprintf("%x", sha256.Sum256([]byte(leaked)))))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		password string
		valid    bool
	}{
		{strings.Repeat("я", 14), false}, {strings.Repeat("я", 15), true},
		{strings.Repeat("ю", 128), true}, {strings.Repeat("ю", 129), false},
		{" снег над рекой ", true}, {"123456789012345", false}, {"Password123456!", false}, {"парольпарольпароль", false}, {leaked, false},
	} {
		if err := list.Validate(tc.password); (err == nil) != tc.valid {
			t.Errorf("validation %q: %v", tc.password, err)
		}
	}
}

type capture struct {
	ip           netip.Addr
	account      *app.Account
	verification app.Verification
	body         string
}

func (c *capture) Reserve(_ context.Context, ip netip.Addr, _ time.Time, _ int) error {
	if c.ip == ip {
		return app.ErrRateLimited
	}
	c.ip = ip
	return nil
}

func (c *capture) Issue(ctx context.Context, a *app.Account, v app.Verification, enqueue func(mail.Writer) error) error {
	if a == nil {
		return message.ErrRateLimited
	}
	c.account, c.verification = a, v
	return enqueue(func(_ context.Context, _ message.Action, m message.Message, _, _ time.Time) error {
		c.body = m.Body
		return nil
	})
}

func (c *capture) Verify(_ context.Context, h [32]byte, _ time.Time) error {
	if h != c.verification.Digest {
		return app.ErrVerification
	}
	return nil
}

func TestRegistrationHTTP(t *testing.T) {
	now := time.Now()
	clock := func() time.Time { return now }
	repo := new(capture)
	service := &app.Registration{Repository: repo, Queue: mail.New(nil, nil, time.Minute, clock), Origin: "https://example.invalid", HourlyLimit: 1, Now: clock}
	post := httpPost(t, service, "192.0.2.1:5000")
	const body = `{"name":" Анна ","email":" TEST@example.invalid ","password":" весенний ветер "}`
	post("register", `{}`, 400)
	post("register", body, 200)
	if repo.ip.String() != "192.0.2.1" || repo.account.Name != "Анна" || !strings.HasPrefix(repo.account.PasswordHash, "$argon2id$") || repo.verification.Email != "test@example.invalid" || !repo.verification.Expires.Equal(now.Add(24*time.Hour)) {
		t.Fatal("invalid registration")
	}
	post("register", body, 429)
	post("resend-verification", `{"email":"test@example.invalid"}`, 429)
	_, token, ok := strings.Cut(repo.body, "https://example.invalid/verify-email#token=")
	if !ok || token == "" {
		t.Fatal("missing verification URL")
	}
	post("verify-email", `{"token":"bogus"}`, 400)
	post("verify-email", fmt.Sprintf(`{"token":%q}`, token), 200)
	if !errors.Is(service.VerifyEmail(t.Context(), ""), app.ErrVerification) {
		t.Fatal("accepted empty token")
	}
}

func httpPost(t *testing.T, service *app.Registration, remote string) func(string, string, int) {
	t.Helper()
	mux := runtime.NewServeMux()
	if err := pb.RegisterIdentityServiceHandlerServer(t.Context(), mux, &transport.Server{Registration: service}); err != nil {
		t.Fatal(err)
	}
	return func(path, body string, want int) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/identity/"+path, strings.NewReader(body))
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", "192.0.2.2")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Set-Cookie") != "" {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body)
		}
	}
}
