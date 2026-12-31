package httpapi

import (
	"context"
	"net/http"
	"strings"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"
)

const cookieName = "__Host-session"

func Protect(next http.Handler, origin string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			origins := r.Header.Values("Origin")
			if len(origins) != 1 || origins[0] != origin || origin == "" || origin == "null" {
				http.Error(w, "invalid origin", http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func NewMux() *runtime.ServeMux {
	// Never forward client-supplied Grpc-Metadata-* or expose internal headers.
	deny := func(string) (string, bool) { return "", false }
	return runtime.NewServeMux(
		runtime.WithDisableHTTPMethodOverride(),
		runtime.WithIncomingHeaderMatcher(deny),
		runtime.WithOutgoingHeaderMatcher(deny),
		runtime.WithOutgoingTrailerMatcher(deny),
		runtime.WithMetadata(func(_ context.Context, r *http.Request) metadata.MD {
			agent := strings.Map(func(c rune) rune {
				if c < 32 || c > 126 {
					return -1
				}
				return c
			}, r.UserAgent())
			md := metadata.Pairs("client-agent", agent[:min(512, len(agent))])
			if cookies := r.CookiesNamed(cookieName); len(cookies) == 1 {
				md.Set("session-token", cookies[0].Value)
			}
			return md
		}),
		runtime.WithForwardResponseOption(sessionCookie),
	)
}

func sessionCookie(ctx context.Context, w http.ResponseWriter, _ proto.Message) error {
	md, _ := runtime.ServerMetadataFromContext(ctx)
	c := http.Cookie{Name: cookieName, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode}
	if tokens := md.HeaderMD.Get("session-token"); len(tokens) == 1 {
		c.Value = tokens[0]
		c.MaxAge = 30 * 24 * 60 * 60
	} else if len(md.HeaderMD.Get("clear-session")) == 1 {
		c.MaxAge = -1
	} else {
		return nil
	}
	http.SetCookie(w, &c)
	return nil
}
