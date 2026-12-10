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

// resolveAuthMethod returns the auth method to use, in this order:
//
//  1. the --auth flag;
//  2. the VX_AUTH environment variable;
//  3. jwt, when vx.toml has a [vault.jwt] section whose token file exists;
//  4. auth_method from vx.toml.
//
// Step 3 lets one committed vx.toml serve both a laptop (no token file, so the
// configured method such as oidc applies) and a platform that provides an
// identity token in a file (a cloud sandbox, a CI runner), without flags or
// environment variables in the scripts that call vx.
func resolveAuthMethod(cfg *config.RootConfig) string {
	if flagAuth != "" {
		return flagAuth
	}
	if fromEnv := os.Getenv(authEnvVar); fromEnv != "" {
		return fromEnv
	}
	if file := configuredJWTFile(cfg); file != "" && isRegularFile(file) {
		return authMethodJWT
	}
	return cfg.Vault.AuthMethod
}

// configuredJWTFile returns token_file from [vault.jwt] with ${VAR} references
// expanded. It returns "" when no token file is configured or when a
// referenced variable is unset or empty: a half-expanded path would point at
// the wrong file.
func configuredJWTFile(cfg *config.RootConfig) string {
	raw := cfg.Vault.JWT.TokenFile
	if raw == "" {
		return ""
	}

	missing := false
	expanded := os.Expand(raw, func(name string) string {
		value := os.Getenv(name)
		if value == "" {
			missing = true
		}
		return value
	})
	if missing {
		return ""
	}

	return expanded
}

// isRegularFile reports whether path exists and is a regular file (after
// following symlinks).
func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// jwtSettings holds what a JWT login needs.
type jwtSettings struct {
	mount string
	role  string
	file  string
}

// resolveJWTSettings collects the JWT login settings. Each VX_JWT_* environment
// variable overrides the matching key of [vault.jwt] in vx.toml.
//
// The role also falls back to auth_role, but only when vx.toml itself selects
// the jwt method: with any other configured method, auth_role names a role of
// that method (an OIDC role, say) and must not be sent to a JWT mount.
// An empty mount means Vault's default ("jwt").
func resolveJWTSettings(cfg *config.RootConfig) (jwtSettings, error) {
	settings := jwtSettings{
		mount: firstNonEmpty(os.Getenv(jwtMountEnvVar), cfg.Vault.JWT.Mount),
		role:  firstNonEmpty(os.Getenv(jwtRoleEnvVar), cfg.Vault.JWT.Role),
		file:  firstNonEmpty(os.Getenv(jwtFileEnvVar), configuredJWTFile(cfg)),
	}

	if settings.role == "" && cfg.Vault.AuthMethod == authMethodJWT {
		settings.role = cfg.Vault.AuthRole
	}

	if settings.file == "" {
		return jwtSettings{}, fmt.Errorf(
			"JWT auth requires a token file: set token_file under [vault.jwt] in vx.toml (every ${VAR} it references must be set) or %s",
			jwtFileEnvVar,
		)
	}
	if settings.role == "" {
		return jwtSettings{}, fmt.Errorf(
			"JWT auth requires a role: set role under [vault.jwt] in vx.toml or %s",
			jwtRoleEnvVar,
		)
	}

	return settings, nil
}

// firstNonEmpty returns the first of its arguments that is not empty.
func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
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
