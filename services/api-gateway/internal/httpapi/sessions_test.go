package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	pb "github.com/AntonUpro/voice-ai-platform/proto/gen/go/platform/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

type identityStub struct {
	pb.UnimplementedIdentityServiceServer
	active bool
}

func (s *identityStub) Login(ctx context.Context, _ *pb.LoginRequest) (*pb.LoginResponse, error) {
	s.active = true
	return &pb.LoginResponse{}, grpc.SetHeader(ctx, metadata.Pairs("session-token", "secret"))
}

func (s *identityStub) GetProfile(ctx context.Context, _ *pb.GetProfileRequest) (*pb.GetProfileResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	if len(md.Get("user-id")) != 0 || len(md.Get("role")) != 0 {
		return nil, status.Error(codes.Internal, "spoofed metadata")
	}
	if tokens := md.Get("session-token"); !s.active || len(tokens) != 1 || tokens[0] != "secret" {
		return nil, status.Error(codes.Unauthenticated, "unauthorized")
	}
	return &pb.GetProfileResponse{Name: "First"}, nil
}

func (s *identityStub) Logout(ctx context.Context, _ *pb.LogoutRequest) (*pb.LogoutResponse, error) {
	s.active = false
	return &pb.LogoutResponse{}, grpc.SetHeader(ctx, metadata.Pairs("clear-session", "1"))
}

func TestSessionCookie(t *testing.T) {
	const origin = "https://example.invalid"
	mux := NewMux()
	if err := pb.RegisterIdentityServiceHandlerServer(t.Context(), mux, new(identityStub)); err != nil {
		t.Fatal(err)
	}
	gateway := Protect(mux, origin)
	request := func(method, path, source string, cookie *http.Cookie, want int) *http.Response {
		t.Helper()
		r := httptest.NewRequest(method, origin+"/api/v1/identity/"+path, strings.NewReader("{}"))
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if source != "" {
			r.Header.Set("Origin", source)
		}
		r.Header.Set("Grpc-Metadata-Session-Token", "secret")
		r.Header.Set("Grpc-Metadata-User-Id", "1")
		r.Header.Set("Grpc-Metadata-Role", "owner")
		w := httptest.NewRecorder()
		gateway.ServeHTTP(w, r)
		if w.Code != want || w.Header().Get("Grpc-Metadata-Session-Token") != "" || strings.Contains(w.Body.String(), "secret") || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected response %d %s", w.Code, w.Body)
		}
		return w.Result()
	}
	check := func(r *http.Response) *http.Cookie {
		t.Helper()
		cookies := r.Cookies()
		if len(cookies) != 1 {
			t.Fatal("expected one cookie")
		}
		c := cookies[0]
		if c.Name != "__Host-session" || c.Domain != "" || c.Path != "/" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
			t.Fatal("unsafe cookie")
		}
		return c
	}
	for _, src := range []string{"", "null", "http://example.invalid", "https://example.invalid.evil.invalid"} {
		request("POST", "login", src, nil, 403)
	}
	c := check(request("POST", "login", origin, nil, 200))
	if c.Value != "secret" || c.MaxAge != 30*24*60*60 {
		t.Fatal("invalid login cookie")
	}
	request("GET", "profile", "", nil, 401)
	request("POST", "logout", "https://evil.invalid", c, 403)
	request("PATCH", "profile", "", c, 403)
	request("DELETE", "sessions/1", "null", c, 403)
	request("GET", "profile", "", c, 200)
	removed := check(request("POST", "logout", origin, c, 200))
	if removed.MaxAge >= 0 || removed.Value != "" {
		t.Fatal("cookie retained")
	}
	request("GET", "profile", "", c, 401)
}
