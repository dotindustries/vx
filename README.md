# vx

Vault-backed secret manager for monorepos. Resolves secrets from HashiCorp Vault and injects them as environment variables into any command.

## Install

```bash
brew install dotindustries/tap/vx
```

## Quick start

```bash
# Authenticate with Vault via OIDC
vx login

# Run a command with secrets injected
vx exec -- your-command --flag

# List resolved secrets for a workspace
vx list -w api
```

## Configuration

Root `vx.toml` — defines Vault connection, environments, shared secrets, and workspaces:

```toml
workspaces = [
  "packages/api/vx.toml",
  "web/vx.toml",
]

[vault]
address = "https://vault.example.com"
auth_method = "oidc"
auth_role = "admin"
base_path = "secret"

[environments]
default = "dev"
available = ["dev", "staging", "production"]

[secrets]
DATABASE_URL = "${env}/database/url"
OPENAI_API_KEY = "shared/openai/api_key"

[defaults]
NODE_ENV = "development"

[defaults.production]
NODE_ENV = "production"
```

Workspace `vx.toml` — adds workspace-specific secrets:

```toml
[secrets]
TURSO_PLATFORM_TOKEN = "${env}/database/platform_token"

[defaults]
SOME_KEY = "value"
```

## Local overrides

`vx exec` and `vx list` apply dotenv overrides on top of Vault secrets and `[defaults]`:

1. `.env.local` next to the root `vx.toml`, loaded automatically when present (keep it gitignored)
2. each `--env-file <path>`, in the order given (repeatable; later files win)

```bash
# .env.local
DATABASE_URL=libsql://my-branch.turso.io
DATABASE_AUTH_TOKEN=...
```

Secrets that are overridden are not fetched from Vault. Overridden key names (never values) are logged, and `vx list` marks which keys come from an env file.

Disable auto-loading of `.env.local` with `--no-env-local`, `VX_NO_ENV_LOCAL=1`, or in the root `vx.toml`:

```toml
[env_file]
auto_load = false
```

## Non-interactive authentication

`vx login` opens a browser, which does not work in CI, containers or cloud sandboxes. Two other methods log in without one. Pick the method with `--auth`, the `VX_AUTH` environment variable, or `auth_method` in `vx.toml`, in that order of precedence. `VX_AUTH` lets a platform switch the method without changing the committed config or the scripts that call `vx exec`.

### JWT from a file

For platforms that give a workload a short-lived identity token in a file and keep it fresh (cloud sandboxes, CI runners with OIDC, Kubernetes projected tokens). vx reads the file and logs in through Vault's [JWT auth method](https://developer.hashicorp.com/vault/docs/auth/jwt).

Configure it once in the root `vx.toml`, next to the auth method people use on their own machines:

```toml
[vault]
address = "https://vault.example.com"
auth_method = "oidc"   # laptops: browser login
auth_role = "admin"
base_path = "secret"

[vault.jwt]
mount = "sandbox"                        # optional, defaults to "jwt"
role = "dev-sandbox"
token_file = "${PLATFORM_ID_TOKEN_FILE}" # a path; may reference environment variables
```

vx uses the JWT login **when the token file exists** and `auth_method` otherwise. On a laptop the variable is unset, so nothing changes there; on the platform every `vx exec` logs in with the file, with no flags or extra environment variables in your scripts.

- A `${VAR}` that is unset or empty makes the JWT login unavailable; vx never uses a half-expanded path.
- `--auth` and `VX_AUTH` still win, so `VX_AUTH=oidc` forces the browser login even where the file exists.
- `VX_JWT_FILE`, `VX_JWT_ROLE` and `VX_JWT_MOUNT` override the matching `[vault.jwt]` keys. With `VX_AUTH=jwt` they can replace the section entirely.
- The file is read on every login, so a rotated token is picked up automatically.
- The renewal daemon is not started for JWT logins. When the Vault token expires, the next `vx` command logs in again with the current file. Access therefore ends once the platform stops issuing tokens.

### AppRole

```bash
vx exec --auth approle --role-id <role-id> --secret-id <secret-id> -- your-command
# or: VX_AUTH=approle VX_ROLE_ID=... VX_SECRET_ID=... vx exec -- your-command
```

## Features

- Workspace-scoped secret loading via `vx.toml`
- Parallel Vault reads
- Automatic token renewal daemon
- Environment-aware (dev, staging, prod)

## License

MIT
