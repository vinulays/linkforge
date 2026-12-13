# LinkForge

A URL shortener built with Go, `net/http`, and DynamoDB. Development uses DynamoDB Local through Docker Compose.

## Local setup

Install Go matching `go.mod` and Docker with Compose. Start the database:

```sh
docker compose up -d
```

The application reads process environment variables; it does **not** automatically load `.env`. Use `.env.example` as the reference. In PowerShell, configure the local session:

```powershell
$env:APP_ENV = 'development'
$env:HTTP_PORT = '8080'
$env:BASE_URL = 'http://localhost:8080'
$env:AWS_REGION = 'us-east-1'
$env:DYNAMODB_ENDPOINT = 'http://localhost:8000'
$env:DYNAMODB_TABLE = 'linkforge-links'

go run ./cmd/dbinit
go run ./cmd/api
```

Run initialization once DynamoDB Local accepts connections. No real AWS credentials are required with the local endpoint configured. Compose binds DynamoDB to `127.0.0.1:8000`.

## Create a link

Send `POST /api/links` with `Content-Type: application/json`:

```json
{"url":"https://example.com/article","alias":"Launch_2026-go"}
```

For example, in PowerShell:

```powershell
$body = @{ url = 'https://example.com/article'; alias = 'Launch_2026-go' } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://localhost:8080/api/links -ContentType application/json -Body $body
```

A successful request returns `201 Created`, a `Location` header containing the short URL, `Cache-Control: no-store`, and JSON with `shortCode`, `shortUrl`, `originalUrl`, `createdAt`, and `expiresAt`.

To generate a random eight-character Base62 code, omit `alias` or set it to `null`:

```json
{"url":"https://example.com/article"}
```

An optional `expiresAt` accepts an RFC 3339 timestamp in the future; omitting it or using `null` creates a link without expiration.

### Alias rules

- Use 3–32 ASCII letters, digits, hyphens, or underscores: `[A-Za-z0-9_-]`.
- Aliases preserve case: `Launch` and `launch` are different links.
- Input is not trimmed or normalized. Empty strings, whitespace, Unicode, and other punctuation are invalid.
- `api`, `health`, `ready`, `metrics`, and `admin` are reserved in every casing. Reservations also apply to generated codes. Reserving a name does not add an endpoint.
- An alias can be claimed only once while its database record exists, including when that record is expired or disabled. Creation never overwrites an existing destination or substitutes a random code for an occupied alias.

Errors use `{"error":"..."}`. Invalid or reserved aliases return `400 Bad Request`; occupied aliases return `409 Conflict`. Unexpected failures return `500 Internal Server Error` without exposing internal details.

### Destination URL rules

New destinations must be absolute HTTP or HTTPS URLs of at most **8,192 bytes**. LinkForge preserves the submitted URL in storage; it does not trim it or rebuild its path, query, or fragment.

- Credentials, opaque/relative URLs, malformed percent escapes, raw whitespace, control characters, and raw backslashes are rejected. Percent-encoded ASCII control characters (including CR, LF, and NUL) are also rejected. Escapes are inspected once, without recursive decoding.
- Hostnames must be ASCII DNS names with at least two labels. Each label is 1-63 letters, digits, or hyphens with no leading/trailing hyphen; the hostname is at most 253 characters, excluding an optional terminal dot. Numeric/hexadecimal final labels are rejected unless the entire hostname is a valid canonical IPv4 address.
- ASCII Punycode labels such as `xn--bcher-kva.example` are accepted syntactically. LinkForge does not perform full IDNA validation or convert Unicode hostnames. Unicode paths, queries, and fragments, and percent-encoded spaces remain supported.
- IP literals must use canonical dotted-decimal IPv4 or bracketed IPv6. Legacy integer, octal, hexadecimal, and abbreviated IPv4 forms and IPv6 zone identifiers are rejected. Explicit ports must contain decimal digits and represent 1-65535; an empty port is invalid.
- Single-label names, `localhost`, `local`, `internal`, `home.arpa`, and subdomains of those names are blocked.
- Non-global-unicast and private IP literals are blocked. A static deny table also blocks every prefix in the [IANA IPv4](https://www.iana.org/assignments/iana-ipv4-special-registry/) and [IPv6 special-purpose registries](https://www.iana.org/assignments/iana-ipv6-special-registry/), including terminated and globally reachable assignments. The snapshot was reviewed on **2026-12-08**; both source registries reported **2025-10-09** as their last update. This intentionally conservative policy excludes some publicly reachable special-purpose addresses.
- Destinations matching the configured `BASE_URL` hostname are blocked across all schemes, ports, and paths. Comparison ignores case and one terminal dot, canonicalizes IPs, and treats IPv4-mapped IPv6 as its embedded IPv4 address. Request `Host` headers do not affect the policy.

Examples (with `BASE_URL=http://localhost:8080`):

| Destination | Result |
| --- | --- |
| `https://example.com/a%20b?q=one+two#part` | Accepted |
| `https://xn--bcher-kva.example/page` | Accepted |
| `https://example.com/世界?q=café` | Accepted |
| `https://1.1.1.1:8443/path` | Accepted |
| `https://user:password@example.com` | `400`, invalid destination URL |
| `https://example.com:65536` | `400`, invalid destination URL |
| `http://127.1` | `400`, invalid destination URL |
| `http://169.254.169.254/latest/meta-data/` | `400`, destination URL is not allowed |
| `http://LOCALHOST.:9000/other` | `400`, destination URL is not allowed |

Malformed URLs return `{"error":"invalid destination URL"}`; prohibited destinations return `{"error":"destination URL is not allowed"}`. Both use HTTP `400` and are rejected before code generation or database writes. Local/private addresses remain valid for `BASE_URL` configuration, which must contain only an HTTP(S) scheme and authority, with no path, query, or fragment.

These checks apply only when creating links. Existing records continue to redirect without migration or revalidation. LinkForge performs no DNS lookup, destination fetch, or redirect-chain inspection: a domain can still resolve to a private address or redirect back to LinkForge. This policy does not provide reputation or phishing detection and must not be treated as a complete SSRF defense if server-side fetching is added later.

## Redirects and health

`GET /Launch_2026-go` returns a `302 Found` redirect to the stored destination with `Cache-Control: no-store`. Missing, expired, or disabled links return `404 Not Found`.

`GET /health` returns `{"status":"ok"}`. This currently checks the HTTP process, not database readiness.

## Quality checks

```sh
gofmt -l cmd internal
go vet ./...
go build ./...
go test ./...
go test -race -count=1 ./...
golangci-lint run
```

Formatting is clean when `gofmt -l` prints nothing. Use golangci-lint v2.13, matching the GitHub Actions workflow.

Repository integration tests run when `DYNAMODB_ENDPOINT` is set and require an initialized table. Use only a local development database:

```powershell
$env:DYNAMODB_ENDPOINT = 'http://localhost:8000'
$env:DYNAMODB_TABLE = 'linkforge-links'
go test -count=1 -v ./internal/storage/dynamodb
```

Without an endpoint, integration tests skip. The concurrent alias test verifies exactly one winning claim and removes its alias afterward; the pre-existing repository test leaves its generated record behind.

Run the bounded URL-validation fuzz test separately (it does not need DynamoDB):

```sh
go test ./internal/link -run '^$' -fuzz '^FuzzValidateDestination$' -fuzztime=10s -parallel=2
```
