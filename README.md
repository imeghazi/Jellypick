# JellyPick

A web app where people vote together to choose a movie to watch.

A host creates a party, shares one invite link, and everyone who opens it joins —
members sign in through the identity provider, guests join with a display name and
get a recovery code. The party then moves through four stages: proposing movies,
vetoing the ones nobody wants, ranking what is left, and reading the result.

The whole application is one Go binary. It serves the REST API under `/api/v1`
and the compiled interface from the same origin, so there is no CORS and nothing
else to deploy.

## Layout

```
backend/
  cmd/jellypick/      the entry point
  ent/                the generated data layer
  internal/
    admin/            oversight of every party, account and session
    apierr/           the error type shared by the layers
    authn/            sessions, OIDC, the break-glass login, CSRF
    config/           environment configuration and its validation
    database/         the SQLite connection and the schema
    domain/           the vocabulary the services agree on
    guest/            invite joining and guest recovery
    httpapi/          the REST handlers and the embedded interface
    party/            parties, participants and invitations
    proposal/         the movies a party is deciding on
    tmdb/             the movie metadata proxy
    voting/           the veto and ranking stages, and the outcome
  web/                the Vite and React interface, embedded into the binary
```

## Configuration

Every setting comes from the environment. Copy the example and fill it in:

```bash
cp .env.example .env
```

The binary does not read `.env` itself, so export the variables or let Docker
Compose supply them. The only required setting is `DATABASE_URL`.

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | The port the API and the interface share. |
| `PUBLIC_BASE_URL` | `http://localhost:8080` | Builds the invite links, so it must match what the browser types. |
| `TRUST_PROXY` | `false` | Set to `true` only behind a reverse proxy that sets `X-Forwarded-For`. |
| `TRUSTED_PROXIES` | — | Comma separated proxy networks. When set, the forwarding header is only read from these peers. Empty means the direct peer is the only proxy. |
| `DATABASE_DRIVER` | `sqlite` | The only driver enabled in this build. |
| `DATABASE_URL` | — | A SQLite file path. Required. |
| `AUTO_MIGRATE` | `true` | Creates the schema at startup. Turn it off once established. |
| `SESSION_TTL` | `720h` | How long a browser stays signed in. |
| `COOKIE_NAME` | `jellypick_session` | The session cookie name. |
| `COOKIE_SECURE` | `true` when `PUBLIC_BASE_URL` is `https://`, else `false` | Marks the cookies HTTPS only. |
| `COOKIE_DOMAIN` | — | Scopes the cookie to a domain. |
| `ADMIN_EMAILS` | — | Comma separated. Grants the administrator tier, only when the provider marks the email as verified. |
| `ADMIN_SUBJECTS` | — | Comma separated. Grants the administrator tier. |
| `OIDC_ENABLED` | `false` | Turns on the identity provider login. |
| `OIDC_ISSUER_URL` | — | The provider discovery URL. |
| `OIDC_CLIENT_ID` | — | The provider client. |
| `OIDC_CLIENT_SECRET` | — | The provider secret. |
| `OIDC_SCOPES` | `openid profile email` | The scopes to request. |
| `OIDC_PROVIDER_NAME` | `Single sign-on` | The label on the sign-in button. |
| `LOCAL_AUTH_ENABLED` | `false` | Turns on the break-glass login. |
| `LOCAL_AUTH_USERNAME` | — | Required when the break-glass login is on. |
| `LOCAL_AUTH_PASSWORD` | — | At least 12 characters. |
| `LOCAL_AUTH_ALLOWED_CIDRS` | — | Required when the break-glass login is on. Networks the account works from, checked at sign-in and on every request. |
| `LOCAL_AUTH_SESSION_TTL` | `12h` | How long a break-glass session lasts. It does not slide. |
| `LOCAL_AUTH_RATE_LIMIT` | `10` | Attempts allowed per client. |
| `LOCAL_AUTH_RATE_WINDOW` | `15m` | The window those attempts span. |
| `TMDB_API_KEY` | — | Without it the movie search answers "not configured". |
| `TMDB_LOCALE` | `en-US` | The locale the catalogue is queried in. |
| `TMDB_IMAGE_BASE` | `https://image.tmdb.org/t/p/w500` | The poster URL prefix. |
| `LOG_LEVEL` | `info` | One of `debug`, `info`, `warn`, `error`. |

## Development

The interface is developed with the Vite dev server, which proxies `/api` to the
Go binary, so the two run side by side.

Start the API:

```bash
cd backend
DATABASE_URL=./jellypick.db AUTO_MIGRATE=true PORT=8080 go run ./cmd/jellypick
```

Then the interface, in another shell:

```bash
cd backend/web
bun install
bun run dev
```

The interface is served at <http://localhost:5173> and talks to the API on port
8080. Set `JELLYPICK_API_PORT` when the API listens somewhere else.

### Checks

```bash
# the interface
cd backend/web && bun run typecheck && bun run build

# the API
cd backend && go vet ./... && go test ./...
```

## The local administrator account

Everyday sign-in goes through the identity provider (Authelia). The local
account exists to set the instance up and as a backup when the provider is
down. It always holds the administrator tier.

It is fenced in three ways:

1. **The server.** `LOCAL_AUTH_ALLOWED_CIDRS` is mandatory. The sign-in is
   refused from any other address, and a local session stops working as soon as
   it is used from outside those networks. The account is not even offered on
   the sign-in page from outside.
2. **Its own URL.** The form lives at `/login/local` and posts to
   `/api/v1/auth/local/login`, apart from the provider flow, so the reverse
   proxy can block both paths.
3. **The reverse proxy.** Block `/login/local` and `/api/v1/auth/local/` for
   everything but the local network, and leave them out of Authelia's rules.

With `TRUST_PROXY=true` the client address is taken from the right of
`X-Forwarded-For`, so a client cannot fake a local address by sending the
header itself. If more than one proxy sits in front, list them in
`TRUSTED_PROXIES`.

Caddy:

```caddy
jellypick.example.com {
	@local_admin {
		path /login/local /api/v1/auth/local/*
		not remote_ip 192.168.1.0/24
	}
	respond @local_admin 403

	reverse_proxy jellypick:8080
}
```

nginx:

```nginx
location ~ ^/(login/local|api/v1/auth/local/) {
    allow 192.168.1.0/24;
    deny all;
    proxy_pass http://jellypick:8080;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

Traefik (labels):

```yaml
- traefik.http.routers.jellypick-local.rule=Host(`jellypick.example.com`) && (Path(`/login/local`) || PathPrefix(`/api/v1/auth/local/`))
- traefik.http.routers.jellypick-local.middlewares=lan-only
- traefik.http.middlewares.lan-only.ipallowlist.sourcerange=192.168.1.0/24
```

Check that the proxy sees the real client address. If it sees a router or a
Docker gateway address instead (hairpin NAT, Docker's userland proxy), every
request looks local and both the proxy rule and the server check are useless.

## Production

### Docker

The image builds the interface, embeds it into the binary, and ships a static
binary on a distroless base running as an unprivileged user.

```bash
sudo mkdir -p docker-data && sudo chown -R 65532:65532 docker-data
docker compose up --build
```

The compose file is set up for a reverse proxy on the same host: the port is
bound to `127.0.0.1` and the interface is reached at `PUBLIC_BASE_URL`. For a
quick local try without a proxy, set `PUBLIC_BASE_URL=http://localhost:8080` and
`TRUST_PROXY=false`; the cookies then drop the Secure flag on their own.

### Without Docker

Build the interface first, then the binary that embeds it:

```bash
cd backend/web && bun install && bun run build
cd ../../backend
VERSION=$(sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' web/package.json | head -n 1)
CGO_ENABLED=0 go build -trimpath \
  -ldflags="-s -w -X github.com/imeghazi/jellypick/backend/internal/buildinfo.Version=$VERSION" \
  -o jellypick ./cmd/jellypick
./jellypick
```

Running `go build` without building the interface first still compiles, but the
binary logs a warning and answers browser paths with a not found, because there
is no interface to embed.

### Versioning

The version is written in one place: the `version` field of
`backend/web/package.json`. The image build reads it and stamps it into the
binary, which reports it at `/api/v1/version`, in the startup log and with
`jellypick -version`. Nothing in the environment can override it. A plain
`go run` or `go build` without the flag reports `dev`.

To release, bump that field, then tag the commit, for example `v2.0.0`.