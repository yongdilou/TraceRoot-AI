# OIDC end-to-end test environment

## Purpose

TraceRoot has a browser-level authentication test path that runs the real Vue application, the real oidc-client-ts client, a local OpenID Connect issuer, the Go API resource server, and PostgreSQL.

The suite verifies:

- OIDC discovery, RSA/JWKS signing, Authorization Code flow, enforced PKCE S256, and the configured RFC 8707 `resource` indicator (the mock provider rejects missing or mismatched values).
- Browser callback handling and access-token storage.
- The exact API issuer/audience/expiry checks through the Go RFC 7662 introspection client.
- Bearer-token delivery from the SPA to protected API routes.
- System-admin project creation, automatic OWNER assignment, and member grant.
- Full real-API role matrix for OWNER, ADMIN, INVESTIGATOR, VIEWER, and INGESTOR across project read, repository write, OTLP ingest, and member administration.
- Cross-project detail access is denied and project listings remain membership-scoped for every role.
- A user who belongs only to a second project cannot read Repository, Investigation, or Claim resources from the first project by their resource IDs; the API resolves each resource's owning project before checking membership.
- ADMIN may grant ordinary roles but cannot grant OWNER or modify an existing OWNER; VIEWER cannot mutate project membership.
- Membership revocation takes effect on the very next protected request, without waiting for access-token expiry.
- OWNER/ADMIN can query the project-level metadata-only request correlation view across Claim, Investigation and membership event streams; E2E verifies exact request-ID matching, payload omission, tenant scoping and role denial for INVESTIGATOR/VIEWER/INGESTOR. The view is a projection only and does not merge or verify the original hash chains.
- OWNER/ADMIN can read a member's immutable audit timeline; VIEWER is denied. E2E checks grant/revoke events, prior/new role and status, the authenticated actor subject, and exact equality between each mutation response's `X-Request-ID` and the persisted audit event's `request_id`.
- IdP outage returns 503 without clearing a valid browser session.
- Revocation makes introspection inactive; the next API request returns 401 and the SPA clears the rejected session.
- The five-role permission matrix is exercised against live protected endpoints: project read, repository creation, OTLP trace ingest, and member listing.
- A second project has no memberships for the role fixtures; direct project reads are forbidden and membership-scoped project listings do not disclose it.
- Revoking a Viewer membership is checked with the same still-valid token; its next project request is denied immediately.
- The membership audit endpoint reads the append-only PostgreSQL event table, is served with `Cache-Control: no-store`, and is restricted by the same project OWNER/ADMIN permission check as member management.

## Components

| Component | Test implementation |
|---|---|
| Browser | Playwright 1.66.1 / Chromium |
| Frontend | Existing Vue 3 + Vite app |
| OIDC client | Existing oidc-client-ts Authorization Code + PKCE implementation |
| Mock issuer | oauth2-mock-server 9.5.0, RS256 key, Discovery, JWKS, token, end-session |
| Resource server | Actual Go API process and authn.Introspector |
| Database | Actual PostgreSQL 16 with every migration applied |

The mock issuer requires a non-empty `code_challenge` with `code_challenge_method=S256` and an exact `resource` value matching the configured API audience before it will redirect an authorization code. The browser test checks both observations at the provider boundary, so a missing or mismatched frontend resource indicator cannot pass merely because the test issuer later adds an API audience to the token. The issuer also advertises dedicated form-parsing introspection and revocation routes in its Discovery document. It validates the resource-server's Basic client authentication, returns the signed access token's issuer, audience, subject and expiry, and maintains an in-memory revoked-token set for the duration of the test process.

The test process binds the mock issuer to 127.0.0.1 only. Its subject-switch and outage-control routes are test fixtures, not application endpoints.

## Run locally

Start PostgreSQL with the repository Compose configuration:

```bash
docker compose up -d postgres
```

For a fresh PostgreSQL volume, Compose applies the migration directory during initial database creation. For an existing volume, ensure the latest migrations and assertions have been applied before the test.

Start the API in a separate terminal:

```bash
cd backend

APP_ENV=development \
HTTP_ADDR=127.0.0.1:8080 \
DATABASE_URL='postgres://traceroot:traceroot_dev_only@127.0.0.1:5432/traceroot?sslmode=disable' \
AUTH_INTROSPECTION_URL='http://127.0.0.1:8092/__test/introspect' \
AUTH_ISSUER='http://127.0.0.1:8092' \
AUTH_AUDIENCE='https://traceroot-api.test' \
AUTH_CLIENT_ID='traceroot-resource-server' \
AUTH_CLIENT_SECRET='mock-introspection-secret' \
AUTH_SYSTEM_ADMIN_SUBJECTS='johndoe' \
go run ./cmd/api
```

In another terminal, install the frontend dependencies and Chromium once, then run the suite:

```bash
cd frontend
npm ci
npx playwright install chromium
npm run test:e2e
```

Playwright starts the loopback-only Mock OIDC Provider and Vite development server automatically. The Vite proxy forwards API and health requests to the local Go API.

The test subject johndoe is a configured test-only system administrator. The suite creates uniquely named projects and a test Viewer membership in the selected database.

## CI behavior

The auth-e2e GitHub Actions job provisions an isolated PostgreSQL 16 service, applies all SQL migrations, builds and starts the Go API with test-only introspection settings, installs frontend dependencies and Chromium, then runs the browser suite. No live IdP credentials are required.

The regular backend unit-test, frontend dependency audit/build, and standalone PostgreSQL migration jobs remain separate checks.

The migration assertion for project memberships verifies the complete `GRANTED → ROLE_CHANGED → REVOKED` audit sequence, including the authenticated actor subject, previous/new role and status fields, and request ID propagation. It also verifies that no-op updates do not append misleading events and that the event table remains append-only.

Request IDs are correlation metadata only. Clients may supply `X-Request-ID`, but the API accepts it only when it is 1–128 ASCII characters from `[A-Za-z0-9._:-]`. Missing or invalid values are replaced with a server-generated 128-bit hexadecimal ID. The value is not treated as an authenticated identity, trusted source claim, or digital signature. Audit actor identity is derived from the server-validated OAuth2 subject.

## Security boundary

**Never expose this mock issuer outside loopback or use its credentials in a shared environment.** It is a development/test dependency, not a hardened identity provider. The provider uses ephemeral signing keys and in-memory subjects/tokens, and contains explicit test-control routes. The hard-coded test secret and system-admin subject are valid only for this isolated test setup.

This suite proves the configured client/resource-server integration against the mock issuer. It does not replace an integration test with the intended production IdP, which must still validate provider-specific discovery metadata, API audience issuance, revocation and end-session behavior.