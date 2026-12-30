package architecture

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

const (
	module   = "github.com/AntonUpro/voice-ai-platform/"
	platform = "services/platform/internal/"
	gateway  = "services/voice-gateway/internal/"
)

// go list resolves active build tags and excludes imports from _test.go.
// Check the full dependency set so a helper cannot hide a forbidden import.
func TestArchitecture(t *testing.T) {
	cmd := exec.Command("go", "list", "-json=ImportPath,Imports,Deps", "./services/...", "./internal/...")
	cmd.Dir = "../.."
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	dec := json.NewDecoder(bytes.NewReader(output))
	for dec.More() {
		var pkg struct {
			ImportPath string
			Imports    []string
			Deps       []string
		}
		if err := dec.Decode(&pkg); err != nil {
			t.Fatal(err)
		}
		from, ok := strings.CutPrefix(pkg.ImportPath, module)
		if !ok {
			t.Fatalf("unexpected module path %q, update architecture checks", pkg.ImportPath)
		}
		// Report a direct import first when both it and its dependencies violate the rule.
		for _, dep := range append(pkg.Imports, pkg.Deps...) {
			to := strings.TrimPrefix(dep, module)
			if reason := violation(from, to); reason != "" {
				t.Errorf("%s depends on %s: %s (see docs/platform-modules.md)", from, to, reason)
				break
			}
		}
	}
}

func within(path, root string) bool {
	return path == root || strings.HasPrefix(path, root+"/")
}

// Platform packages follow <module>/<layer>[/<adapter>...].
func layer(path string) string {
	rest, ok := strings.CutPrefix(path, platform)
	if !ok {
		return ""
	}
	_, rest, _ = strings.Cut(rest, "/")
	name, _, _ := strings.Cut(rest, "/")
	return name
}

func violation(from, to string) string {
	db := within(to, "github.com/jackc/pgx") || within(to, "database/sql") || within(to, platform+"dbscope")
	rpc := within(to, "google.golang.org/grpc") || within(to, "google.golang.org/protobuf") ||
		within(to, "github.com/golang/protobuf") || within(to, "proto/gen/go")
	if within(from, "services/api-gateway") || within(from, "services/voice-gateway") {
		if db {
			return "gateways access data through Platform"
		}
	}
	if within(from, "internal/dialogue") || within(from, gateway+"session") {
		otherServicePackage := strings.HasPrefix(to, "services/") &&
			!(within(from, gateway+"session") && within(to, gateway+"session"))
		if db || rpc || within(to, "net/http") || otherServicePackage {
			return "keep dialogue and session independent of adapters"
		}
	}
	if !strings.HasPrefix(from, platform) || within(from, platform+"dbscope") {
		return ""
	}
	src, dst := layer(from), layer(to)
	if db && src != "repository" {
		return "keep database access in repositories or dbscope"
	}
	if rpc && src != "transport" {
		return "keep RPC types in transport"
	}
	if src == "domain" || src == "application" {
		if within(to, "net/http") || within(to, "net/smtp") {
			return "move network clients to adapters"
		}
		if strings.HasPrefix(to, platform) && dst != "domain" && !(src == "application" && dst == "application") {
			return "domain and application must not depend on outer layers"
		}
	}
	if src == "transport" && dst == "repository" || src == "repository" && dst == "transport" {
		return "connect transport and storage through application"
	}
	return ""
}
