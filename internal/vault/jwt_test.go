package vault

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// writeJWTFile writes content to a token file in a temp dir and returns its path.
func writeJWTFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "token.jwt")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatalf("writing token file: %v", err)
	}

	return path
}

// jwtLoginServer answers the JWT login endpoint with a fixed client token and
// records the request path and body it received.
func jwtLoginServer(t *testing.T, gotPath *string, gotBody *map[string]string) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*gotPath = r.URL.Path

		if err := json.NewDecoder(r.Body).Decode(gotBody); err != nil {
			t.Errorf("decoding login body: %v", err)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"auth":{"client_token":"hvs.test-token","lease_duration":900,"renewable":true}}`))
	}))
	t.Cleanup(srv.Close)

	return srv
}

func TestJWTAuth_LogsInWithFileContents(t *testing.T) {
	var gotPath string
	gotBody := map[string]string{}
	srv := jwtLoginServer(t, &gotPath, &gotBody)

	client, err := NewClient(srv.URL, "secret")
	if err != nil {
		t.Fatalf("unexpected error creating client: %v", err)
	}

	// Trailing newline, as most writers leave one.
	jwtPath := writeJWTFile(t, "header.payload.signature\n")

	if err := JWTAuth(client, "sandbox", "dev-sandbox", jwtPath); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotPath != "/v1/auth/sandbox/login" {
		t.Errorf("login path = %q, want %q", gotPath, "/v1/auth/sandbox/login")
	}
	if gotBody["role"] != "dev-sandbox" {
		t.Errorf("role = %q, want %q", gotBody["role"], "dev-sandbox")
	}
	if gotBody["jwt"] != "header.payload.signature" {
		t.Errorf("jwt = %q, want the trimmed file contents", gotBody["jwt"])
	}
	if client.Token() != "hvs.test-token" {
		t.Errorf("client token = %q, want %q", client.Token(), "hvs.test-token")
	}
}

func TestJWTAuth_DefaultMount(t *testing.T) {
	tests := []struct {
		name  string
		mount string
		want  string
	}{
		{"empty mount", "", "/v1/auth/jwt/login"},
		{"only slashes", "/", "/v1/auth/jwt/login"},
		{"surrounding slashes", "/sandbox/", "/v1/auth/sandbox/login"},
		{"nested mount", "team/sandbox", "/v1/auth/team/sandbox/login"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotPath string
			gotBody := map[string]string{}
			srv := jwtLoginServer(t, &gotPath, &gotBody)

			client, err := NewClient(srv.URL, "secret")
			if err != nil {
				t.Fatalf("unexpected error creating client: %v", err)
			}

			if err := JWTAuth(client, tt.mount, "role", writeJWTFile(t, "a.b.c")); err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if gotPath != tt.want {
				t.Errorf("login path = %q, want %q", gotPath, tt.want)
			}
		})
	}
}

func TestJWTAuth_RereadsFileOnEveryLogin(t *testing.T) {
	var gotPath string
	gotBody := map[string]string{}
	srv := jwtLoginServer(t, &gotPath, &gotBody)

	client, err := NewClient(srv.URL, "secret")
	if err != nil {
		t.Fatalf("unexpected error creating client: %v", err)
	}

	jwtPath := writeJWTFile(t, "first.token.value")
	if err := JWTAuth(client, "jwt", "role", jwtPath); err != nil {
		t.Fatalf("unexpected error on first login: %v", err)
	}

	// The platform rotates the file in place.
	if err := os.WriteFile(jwtPath, []byte("second.token.value"), 0600); err != nil {
		t.Fatalf("rotating token file: %v", err)
	}
	if err := JWTAuth(client, "jwt", "role", jwtPath); err != nil {
		t.Fatalf("unexpected error on second login: %v", err)
	}

	if gotBody["jwt"] != "second.token.value" {
		t.Errorf("jwt = %q, want the rotated token", gotBody["jwt"])
	}
}

func TestJWTAuth_EmptyRole(t *testing.T) {
	client, err := NewClient("http://127.0.0.1:8200", "secret")
	if err != nil {
		t.Fatalf("unexpected error creating client: %v", err)
	}

	if err := JWTAuth(client, "jwt", "", writeJWTFile(t, "a.b.c")); err == nil {
		t.Fatal("expected error for empty role, got nil")
	}
}

func TestJWTAuth_EmptyPath(t *testing.T) {
	client, err := NewClient("http://127.0.0.1:8200", "secret")
	if err != nil {
		t.Fatalf("unexpected error creating client: %v", err)
	}

	if err := JWTAuth(client, "jwt", "role", ""); err == nil {
		t.Fatal("expected error for empty token file path, got nil")
	}
}

func TestJWTAuth_MissingFile(t *testing.T) {
	client, err := NewClient("http://127.0.0.1:8200", "secret")
	if err != nil {
		t.Fatalf("unexpected error creating client: %v", err)
	}

	missing := filepath.Join(t.TempDir(), "does-not-exist.jwt")
	if err := JWTAuth(client, "jwt", "role", missing); err == nil {
		t.Fatal("expected error for missing token file, got nil")
	}
}

func TestJWTAuth_EmptyFile(t *testing.T) {
	client, err := NewClient("http://127.0.0.1:8200", "secret")
	if err != nil {
		t.Fatalf("unexpected error creating client: %v", err)
	}

	if err := JWTAuth(client, "jwt", "role", writeJWTFile(t, "  \n")); err == nil {
		t.Fatal("expected error for empty token file, got nil")
	}
}

func TestJWTAuth_ServerRejects(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"errors":["error validating token: invalid audience (aud) claim"]}`))
	}))
	t.Cleanup(srv.Close)

	client, err := NewClient(srv.URL, "secret")
	if err != nil {
		t.Fatalf("unexpected error creating client: %v", err)
	}

	if err := JWTAuth(client, "jwt", "role", writeJWTFile(t, "a.b.c")); err == nil {
		t.Fatal("expected error when Vault rejects the token, got nil")
	}
	if client.Token() != "" {
		t.Errorf("client token = %q, want empty after a rejected login", client.Token())
	}
}
