package vault

import (
	"fmt"
	"os"
	"strings"
)

// DefaultJWTMount is the mount path Vault uses for the JWT auth method when
// none is given (`vault auth enable jwt`).
const DefaultJWTMount = "jwt"

// JWTAuth authenticates to Vault with a JWT read from a file, using the JWT
// auth method mounted at the given path. This is intended for environments
// where a platform provides a short-lived identity token in a file and keeps
// it fresh (sandboxes, CI runners, Kubernetes projected tokens). The file is
// read on every call, so a rotated token is picked up on the next login.
// On success the client's token is set to the newly obtained token.
func JWTAuth(client *Client, mount string, role string, jwtPath string) error {
	if role == "" {
		return fmt.Errorf("jwt auth: role is required")
	}

	if jwtPath == "" {
		return fmt.Errorf("jwt auth: token file path is required")
	}

	mount = strings.Trim(mount, "/")
	if mount == "" {
		mount = DefaultJWTMount
	}

	raw, err := os.ReadFile(jwtPath)
	if err != nil {
		return fmt.Errorf("jwt auth: reading token file: %w", err)
	}

	jwt := strings.TrimSpace(string(raw))
	if jwt == "" {
		return fmt.Errorf("jwt auth: token file %s is empty", jwtPath)
	}

	data := map[string]interface{}{
		"role": role,
		"jwt":  jwt,
	}

	secret, err := client.inner.Logical().Write("auth/"+mount+"/login", data)
	if err != nil {
		return fmt.Errorf("jwt auth: %w", err)
	}

	if secret == nil || secret.Auth == nil {
		return fmt.Errorf("jwt auth: empty auth response")
	}

	client.SetToken(secret.Auth.ClientToken)

	return nil
}
