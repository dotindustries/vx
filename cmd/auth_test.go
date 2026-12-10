package cmd

import (
	"testing"

	"go.dot.industries/vx/internal/config"
)

// configWithAuth returns a root config with the given vx.toml auth settings.
func configWithAuth(method string, role string) *config.RootConfig {
	return &config.RootConfig{
		Vault: config.VaultConfig{
			Address:    "https://vault.example.com",
			AuthMethod: method,
			AuthRole:   role,
			BasePath:   "secret",
		},
	}
}

// setAuthFlag sets the --auth flag value for one test.
func setAuthFlag(t *testing.T, value string) {
	t.Helper()

	previous := flagAuth
	flagAuth = value
	t.Cleanup(func() { flagAuth = previous })
}

func TestResolveAuthMethod(t *testing.T) {
	tests := []struct {
		name   string
		flag   string
		env    string
		config string
		want   string
	}{
		{"config only", "", "", "oidc", "oidc"},
		{"env overrides config", "", "jwt", "oidc", "jwt"},
		{"flag overrides env and config", "approle", "jwt", "oidc", "approle"},
		{"flag overrides config", "jwt", "", "oidc", "jwt"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setAuthFlag(t, tt.flag)
			t.Setenv(authEnvVar, tt.env)

			got := resolveAuthMethod(configWithAuth(tt.config, ""))
			if got != tt.want {
				t.Errorf("resolveAuthMethod() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResolveJWTSettings_FromEnv(t *testing.T) {
	t.Setenv(jwtFileEnvVar, "/run/identity/token.jwt")
	t.Setenv(jwtRoleEnvVar, "dev-sandbox")
	t.Setenv(jwtMountEnvVar, "sandbox")

	got, err := resolveJWTSettings(configWithAuth("oidc", "admin"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := jwtSettings{mount: "sandbox", role: "dev-sandbox", file: "/run/identity/token.jwt"}
	if got != want {
		t.Errorf("resolveJWTSettings() = %+v, want %+v", got, want)
	}
}

func TestResolveJWTSettings_MountIsOptional(t *testing.T) {
	t.Setenv(jwtFileEnvVar, "/run/identity/token.jwt")
	t.Setenv(jwtRoleEnvVar, "dev-sandbox")
	t.Setenv(jwtMountEnvVar, "")

	got, err := resolveJWTSettings(configWithAuth("oidc", "admin"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.mount != "" {
		t.Errorf("mount = %q, want empty so the Vault default applies", got.mount)
	}
}

func TestResolveJWTSettings_RoleFromConfigOnlyForJWTConfig(t *testing.T) {
	t.Setenv(jwtFileEnvVar, "/run/identity/token.jwt")
	t.Setenv(jwtRoleEnvVar, "")
	t.Setenv(jwtMountEnvVar, "")

	// vx.toml selects jwt: its auth_role is a JWT role.
	got, err := resolveJWTSettings(configWithAuth("jwt", "ci"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.role != "ci" {
		t.Errorf("role = %q, want %q from vx.toml", got.role, "ci")
	}

	// vx.toml selects oidc and jwt comes from VX_AUTH: auth_role is an OIDC
	// role and must not be used for the JWT login.
	if _, err := resolveJWTSettings(configWithAuth("oidc", "admin")); err == nil {
		t.Fatal("expected an error when the only role is an OIDC role, got nil")
	}
}

func TestResolveJWTSettings_EnvRoleWinsOverConfig(t *testing.T) {
	t.Setenv(jwtFileEnvVar, "/run/identity/token.jwt")
	t.Setenv(jwtRoleEnvVar, "dev-sandbox")
	t.Setenv(jwtMountEnvVar, "")

	got, err := resolveJWTSettings(configWithAuth("jwt", "ci"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.role != "dev-sandbox" {
		t.Errorf("role = %q, want %q from the environment", got.role, "dev-sandbox")
	}
}

func TestResolveJWTSettings_RequiresFile(t *testing.T) {
	t.Setenv(jwtFileEnvVar, "")
	t.Setenv(jwtRoleEnvVar, "dev-sandbox")
	t.Setenv(jwtMountEnvVar, "")

	if _, err := resolveJWTSettings(configWithAuth("jwt", "ci")); err == nil {
		t.Fatal("expected an error without a token file, got nil")
	}
}

func TestUsesRenewalDaemon(t *testing.T) {
	tests := []struct {
		method string
		want   bool
	}{
		{authMethodOIDC, true},
		{authMethodAppRole, true},
		{authMethodJWT, false},
	}

	for _, tt := range tests {
		if got := usesRenewalDaemon(tt.method); got != tt.want {
			t.Errorf("usesRenewalDaemon(%q) = %v, want %v", tt.method, got, tt.want)
		}
	}
}

func TestReauthNotice(t *testing.T) {
	if got := reauthNotice(authMethodOIDC); got != "opening browser for authentication..." {
		t.Errorf("reauthNotice(oidc) = %q", got)
	}
	if got := reauthNotice(authMethodJWT); got != "authenticating with jwt..." {
		t.Errorf("reauthNotice(jwt) = %q", got)
	}
}
