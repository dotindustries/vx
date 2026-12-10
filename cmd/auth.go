package cmd

import (
	"fmt"
	"os"

	"go.dot.industries/vx/internal/config"
)

const (
	authMethodOIDC    = "oidc"
	authMethodAppRole = "approle"
	authMethodJWT     = "jwt"

	authEnvVar     = "VX_AUTH"
	jwtFileEnvVar  = "VX_JWT_FILE"
	jwtRoleEnvVar  = "VX_JWT_ROLE"
	jwtMountEnvVar = "VX_JWT_MOUNT"
)

// resolveAuthMethod returns the auth method to use: the --auth flag, then the
// VX_AUTH environment variable, then auth_method from vx.toml. The env var
// lets a platform (a sandbox, a CI runner) switch the method without changing
// the committed config or the scripts that call vx.
func resolveAuthMethod(cfg *config.RootConfig) string {
	if flagAuth != "" {
		return flagAuth
	}
	if fromEnv := os.Getenv(authEnvVar); fromEnv != "" {
		return fromEnv
	}
	return cfg.Vault.AuthMethod
}

// jwtSettings holds what a JWT login needs.
type jwtSettings struct {
	mount string
	role  string
	file  string
}

// resolveJWTSettings reads the JWT login settings from the environment.
// The role falls back to auth_role from vx.toml only when vx.toml itself
// selects the jwt method: with any other configured method, auth_role names a
// role of that method (an OIDC role, say) and must not be sent to a JWT mount.
// An empty mount means Vault's default ("jwt").
func resolveJWTSettings(cfg *config.RootConfig) (jwtSettings, error) {
	settings := jwtSettings{
		mount: os.Getenv(jwtMountEnvVar),
		role:  os.Getenv(jwtRoleEnvVar),
		file:  os.Getenv(jwtFileEnvVar),
	}

	if settings.role == "" && cfg.Vault.AuthMethod == authMethodJWT {
		settings.role = cfg.Vault.AuthRole
	}

	if settings.file == "" {
		return jwtSettings{}, fmt.Errorf("JWT auth requires %s (path to a file holding the JWT)", jwtFileEnvVar)
	}
	if settings.role == "" {
		return jwtSettings{}, fmt.Errorf("JWT auth requires %s (or auth_role in vx.toml when auth_method is %q)", jwtRoleEnvVar, authMethodJWT)
	}

	return settings, nil
}

// usesRenewalDaemon reports whether a login with the given method should be
// followed by starting the token renewal daemon. JWT logins are not: the
// platform keeps the JWT file fresh, so vx logs in again when the Vault token
// expires. Renewing instead would keep a token alive after the platform has
// stopped issuing JWTs for it.
func usesRenewalDaemon(authMethod string) bool {
	return authMethod != authMethodJWT
}

// reauthNotice describes what vx is about to do to obtain a token, for the
// log line shown when no usable cached token exists.
func reauthNotice(authMethod string) string {
	if authMethod == authMethodOIDC {
		return "opening browser for authentication..."
	}
	return fmt.Sprintf("authenticating with %s...", authMethod)
}
