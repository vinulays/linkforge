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
