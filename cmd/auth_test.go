package cmd

import (
	"os"
	"path/filepath"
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

// configWithJWTSection returns a root config whose vx.toml selects oidc and
// also carries a [vault.jwt] section.
func configWithJWTSection(jwt config.JWTConfig) *config.RootConfig {
	cfg := configWithAuth("oidc", "admin")
	cfg.Vault.JWT = jwt
	return cfg
}

// writeTokenFile creates a token file in a temp dir and returns its path.
func writeTokenFile(t *testing.T) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "token.jwt")
	if err := os.WriteFile(path, []byte("a.b.c"), 0600); err != nil {
		t.Fatalf("writing token file: %v", err)
	}
	return path
}

// clearAuthEnv removes every auth-related override for one test.
func clearAuthEnv(t *testing.T) {
	t.Helper()

	setAuthFlag(t, "")
	t.Setenv(authEnvVar, "")
	t.Setenv(jwtFileEnvVar, "")
	t.Setenv(jwtRoleEnvVar, "")
	t.Setenv(jwtMountEnvVar, "")
}

func TestResolveAuthMethod_JWTSectionWithExistingFile(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("PLATFORM_TOKEN_FILE", writeTokenFile(t))

	cfg := configWithJWTSection(config.JWTConfig{Role: "dev-sandbox", TokenFile: "${PLATFORM_TOKEN_FILE}"})

	if got := resolveAuthMethod(cfg); got != authMethodJWT {
		t.Errorf("resolveAuthMethod() = %q, want %q when the token file exists", got, authMethodJWT)
	}
}

func TestResolveAuthMethod_JWTSectionFallsBackToConfiguredMethod(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "does-not-exist.jwt")
	directory := t.TempDir()

	tests := []struct {
		name      string
		envValue  string
		tokenFile string
	}{
		{"variable unset (a laptop)", "", "${PLATFORM_TOKEN_FILE}"},
		{"variable unset inside a longer path", "", "${PLATFORM_TOKEN_FILE}/token.jwt"},
		{"file does not exist", missingFile, "${PLATFORM_TOKEN_FILE}"},
		{"path is a directory", directory, "${PLATFORM_TOKEN_FILE}"},
		{"literal path that does not exist", "", missingFile},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearAuthEnv(t)
			t.Setenv("PLATFORM_TOKEN_FILE", tt.envValue)

			cfg := configWithJWTSection(config.JWTConfig{Role: "dev-sandbox", TokenFile: tt.tokenFile})

			if got := resolveAuthMethod(cfg); got != authMethodOIDC {
				t.Errorf("resolveAuthMethod() = %q, want the configured %q", got, authMethodOIDC)
			}
		})
	}
}

func TestResolveAuthMethod_ExplicitChoiceBeatsJWTSection(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("PLATFORM_TOKEN_FILE", writeTokenFile(t))
	cfg := configWithJWTSection(config.JWTConfig{Role: "dev-sandbox", TokenFile: "${PLATFORM_TOKEN_FILE}"})

	t.Setenv(authEnvVar, authMethodOIDC)
	if got := resolveAuthMethod(cfg); got != authMethodOIDC {
		t.Errorf("with %s=oidc: resolveAuthMethod() = %q, want %q", authEnvVar, got, authMethodOIDC)
	}

	setAuthFlag(t, authMethodAppRole)
	if got := resolveAuthMethod(cfg); got != authMethodAppRole {
		t.Errorf("with --auth approle: resolveAuthMethod() = %q, want %q", got, authMethodAppRole)
	}
}

func TestResolveJWTSettings_FromConfigSection(t *testing.T) {
	clearAuthEnv(t)
	tokenFile := writeTokenFile(t)
	t.Setenv("PLATFORM_TOKEN_FILE", tokenFile)

	cfg := configWithJWTSection(config.JWTConfig{
		Mount:     "sandbox",
		Role:      "dev-sandbox",
		TokenFile: "${PLATFORM_TOKEN_FILE}",
	})

	got, err := resolveJWTSettings(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := jwtSettings{mount: "sandbox", role: "dev-sandbox", file: tokenFile}
	if got != want {
		t.Errorf("resolveJWTSettings() = %+v, want %+v", got, want)
	}
}

func TestResolveJWTSettings_EnvOverridesConfigSection(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("PLATFORM_TOKEN_FILE", "/from/config.jwt")
	t.Setenv(jwtFileEnvVar, "/from/env.jwt")
	t.Setenv(jwtRoleEnvVar, "env-role")
	t.Setenv(jwtMountEnvVar, "env-mount")

	cfg := configWithJWTSection(config.JWTConfig{
		Mount:     "config-mount",
		Role:      "config-role",
		TokenFile: "${PLATFORM_TOKEN_FILE}",
	})

	got, err := resolveJWTSettings(cfg)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := jwtSettings{mount: "env-mount", role: "env-role", file: "/from/env.jwt"}
	if got != want {
		t.Errorf("resolveJWTSettings() = %+v, want %+v", got, want)
	}
}

func TestResolveJWTSettings_UnsetVariableIsAnError(t *testing.T) {
	clearAuthEnv(t)
	t.Setenv("PLATFORM_TOKEN_FILE", "")

	cfg := configWithJWTSection(config.JWTConfig{Role: "dev-sandbox", TokenFile: "${PLATFORM_TOKEN_FILE}/token.jwt"})

	// Forced with VX_AUTH=jwt on a machine without the variable: the half
	// expanded path "/token.jwt" must not be used.
	if _, err := resolveJWTSettings(cfg); err == nil {
		t.Fatal("expected an error when the token file variable is unset, got nil")
	}
}

func TestConfiguredJWTFile(t *testing.T) {
	tests := []struct {
		name      string
		envValue  string
		tokenFile string
		want      string
	}{
		{"not configured", "/run/token.jwt", "", ""},
		{"literal path", "", "/run/token.jwt", "/run/token.jwt"},
		{"braced variable", "/run/token.jwt", "${PLATFORM_TOKEN_FILE}", "/run/token.jwt"},
		{"bare variable", "/run/token.jwt", "$PLATFORM_TOKEN_FILE", "/run/token.jwt"},
		{"variable as a directory", "/run", "${PLATFORM_TOKEN_FILE}/token.jwt", "/run/token.jwt"},
		{"unset variable", "", "${PLATFORM_TOKEN_FILE}/token.jwt", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("PLATFORM_TOKEN_FILE", tt.envValue)

			cfg := configWithJWTSection(config.JWTConfig{TokenFile: tt.tokenFile})
			if got := configuredJWTFile(cfg); got != tt.want {
				t.Errorf("configuredJWTFile() = %q, want %q", got, tt.want)
			}
		})
	}
}
