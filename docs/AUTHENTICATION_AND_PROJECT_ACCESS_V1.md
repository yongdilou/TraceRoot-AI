# Authentication and project authorization V1

## Security boundary

The API is a resource server. The Vue frontend uses OpenID Connect Authorization Code Flow with PKCE through `oidc-client-ts`; it is a public client and contains no client secret. The backend accepts OAuth2 bearer access tokens and validates each protected request through an RFC 7662 token-introspection endpoint.

A protected request is accepted only when all of these checks pass:

1. The bearer token is active at the configured introspection endpoint.
2. The introspection result has the exact configured issuer and audience.
3. The token has a future expiration and is not before its \`nbf\` time.
4. The verified subject has an ACTIVE membership in the project that owns the requested resource, with a role that permits the operation.

The API does not trust user, email, role, project or identity headers supplied by callers. The only project header is \`X-TraceRoot-Project-ID\` on the OTLP ingest route; it is a project selector, and membership/role authorization is still performed after the bearer token is validated.

Introspection is performed on every request; there is no local token cache. Revocation therefore takes effect according to the identity provider's introspection result rather than a TraceRoot cache TTL. The tradeoff is an identity-provider network dependency and additional request latency. Invalid, inactive, expired, wrong-issuer or wrong-audience tokens return HTTP 401. If the identity provider times out, returns a non-200 response, or returns an invalid/oversized protocol response, the API returns HTTP 503 instead; clients should retain the local session and retry rather than treating an IdP outage as a logout. Project-authorization store outages also fail closed with HTTP 503.

## Configuration

Configure the following environment variables:

| Variable | Purpose |
|---|---|
| \`AUTH_INTROSPECTION_URL\` | OAuth2 token introspection endpoint. HTTPS is required except for loopback HTTP in local development. |
| \`AUTH_ISSUER\` | Exact expected issuer identifier returned by introspection. |
| \`AUTH_AUDIENCE\` | API audience that must be present in the introspection result's \`aud\`. |
| \`AUTH_CLIENT_ID\` | Backend introspection client identifier. |
| \`AUTH_CLIENT_SECRET\` | Backend introspection client secret. Store outside source control. |
| \`AUTH_SYSTEM_ADMIN_SUBJECTS\` | Comma-separated, exact issuer subject IDs permitted to create projects and perform global administration. Do not use mutable email addresses. |
| \`AUTH_TIMEOUT_SECONDS\` | Introspection timeout, default 3 seconds, maximum 10 seconds. |

The configured provider must return an introspection response containing \`active\`, \`iss\`, \`aud\`, and \`exp\`, plus either \`sub\` or \`client_id\`. When \`sub\` is absent, the resource server maps the machine identity to \`client:{client_id}\`. Configure service-client memberships using that exact subject.

The introspection endpoint is called with HTTP Basic client authentication and an \`application/x-www-form-urlencoded\` request body containing the access token. No token, client secret, or introspection response body is written to application logs.

In \`APP_ENV=production\`, the API process refuses to start if the introspection configuration is absent or invalid. In local development without authentication configuration, protected routes return HTTP 503; they do not fall back to anonymous access.

## Browser OIDC client

Configure these public frontend variables in the web container (or the Vite environment):

| Variable | Purpose |
|---|---|
| `VITE_OIDC_AUTHORITY` | HTTPS OIDC issuer / discovery authority. |
| `VITE_OIDC_CLIENT_ID` | Public SPA client identifier. No client secret is permitted. |
| `VITE_OIDC_REDIRECT_URI` | Registered callback, normally `https://web.example.com/auth/callback`. |
| `VITE_OIDC_LOGOUT_REDIRECT_URI` | Registered post-logout redirect. |
| `VITE_OIDC_SCOPE` | Requested scopes, default `openid profile`. |
| `VITE_OIDC_RESOURCE` | Optional RFC 8707 resource indicator so the provider issues an access token for the API. |
| `VITE_API_BASE_URL` | Optional API base URL; keep empty when the web proxy serves `/api`. |

Register the application as a **public client** with Authorization Code + PKCE (S256), exact same-origin redirect and post-logout URIs, and CORS enabled for the web origin on discovery/JWKS/token endpoints. Browser redirects must use HTTPS except for loopback-only local development. The access token must be intended for the API audience configured as `AUTH_AUDIENCE`; the provider's introspection response must return the exact `AUTH_ISSUER` and audience expected by the API. The optional `VITE_OIDC_RESOURCE` value is sent through the library's RFC 8707 `resource` parameter. Do not expose `AUTH_CLIENT_SECRET` or any provider client secret to the browser.

The OIDC client stores its protocol state and user session in tab-scoped `sessionStorage`; it does not use `localStorage`. PKCE remains explicitly enabled. Silent renewal is disabled in this first slice: an expired or rejected access token requires a new sign-in. On sign-out, the frontend attempts RFC 7009 token revocation when the provider exposes a compatible revocation endpoint, then continues RP-initiated logout even if revocation is unavailable. Configure MFA, credential lifecycle and account recovery at the identity provider. Provider-specific logout and revocation behavior must be verified during integration.

Protected API requests carry a bearer token only to HTTPS endpoints. HTTP is accepted only for loopback-to-loopback local development; the browser omits cookies, rejects redirects, and disables HTTP cache for authenticated API requests. Keep `VITE_API_BASE_URL` empty when the same-origin web proxy is used.

## Roles

| Role | Read project data | Change project knowledge / run investigation | OTLP ingest | Manage members |
|---|---:|---:|---:|---:|
| \`OWNER\` | Yes | Yes | Yes | Yes |
| \`ADMIN\` | Yes | Yes | Yes | Yes |
| \`INVESTIGATOR\` | Yes | Yes | No | No |
| \`VIEWER\` | Yes | No | No | No |
| \`INGESTOR\` | No | No | Yes | No |

A configured system administrator is an out-of-band global principal and can administer all projects. A project \`ADMIN\` cannot grant or modify \`OWNER\` or \`ADMIN\` memberships; only an \`OWNER\` or configured system administrator can do that.

Project creation and global project listing are restricted to configured system administrators. A newly created project's verified creator is automatically assigned \`OWNER\` in the same database transaction. Ordinary members receive only projects for which they have an ACTIVE membership from \`GET /api/v1/projects\`.

## Project membership API

- \`GET /api/v1/projects/{projectID}/members\` lists members; requires \`OWNER\` or \`ADMIN\`.
- \`PUT /api/v1/projects/{projectID}/members/{subject}\` creates/reactivates a membership or changes its role. JSON body: \`{"role":"VIEWER"}\`.
- \`DELETE /api/v1/projects/{projectID}/members/{subject}\` revokes an active membership. Rows are not physically deleted.

Member changes append an immutable audit event. The database rejects physical membership deletion and prevents an update/revocation that would leave a project without an ACTIVE OWNER. Existing projects created before migration 018 have no inferred owner; a configured system administrator must assign their first OWNER through the membership API.

## Resource-to-project authorization

Routes with an explicit project ID are authorized against that project. For routes whose path contains only a resource ID, the API resolves the resource's project before checking membership:

- Repository-backed source, index and graph routes resolve through \`repositories.project_id\`.
- Investigation, dossier, hypothesis, test and run routes resolve through \`investigations.project_id\`.
- Claim routes resolve through \`claims.project_id\`.
- Log search reads the project selector from its bounded request body and restores the body before the handler consumes it.
- OTLP ingest reads the project selector from \`X-TraceRoot-Project-ID\`, then checks the verified client/user membership with the \`INGEST\` permission.

Unrecognized or unscoped protected routes are denied. Health/readiness and read-only API metadata/capability discovery remain public and contain no project evidence.

## Database rollout

Apply migrations in filename order, including:

- \`017_evidence_derivation_lineage.sql\` for immutable evidence lineage and monotonic taint propagation.
- \`018_project_memberships.sql\` for project memberships, audited changes and initial-owner assignment.

The CI migration job applies every migration to a fresh PostgreSQL 16 database and executes every SQL assertion file. Existing projects from before migration 018 remain without inferred memberships until an operator bootstraps an OWNER. Do not mass-assign project ownership from email or unverified application metadata.

## Known limitations

- The frontend OIDC flow is provider-configurable and is exercised end-to-end against a loopback-only Mock OIDC Provider and the real Go API/PostgreSQL stack. It has not yet been tested against a live production identity provider. Discovery, token, JWKS, introspection audience, provider-specific revocation and RP-initiated logout behavior must still be verified with the selected provider.
- This version does not include organization/group synchronization, SCIM, invitation emails or a user directory.
- System administrators are configured as exact subject IDs and require an application restart to change.
- Introspection requires the identity provider to be reachable for every protected API request.
- Database membership permissions are enforced by the API layer and database constraints; deployment must still restrict direct database credentials to trusted operators and the backend service.
- This is not yet an independent security audit or a live-provider integration test. Configure and test against the intended identity provider before production rollout.

## Automated OIDC end-to-end test

The repository includes a loopback-only Mock OIDC Provider and Playwright Chromium suite. It exercises the browser's real oidc-client-ts Authorization Code + PKCE flow, the mock issuer's RSA/JWKS and token endpoints, the actual Go API's RFC 7662 introspection client, PostgreSQL-backed project creation/membership, Viewer isolation, IdP outage semantics (503), and revoked-token behavior (401). See [OIDC end-to-end testing](OIDC_E2E_TESTING.md) for local setup and the CI topology.

This validates an interoperable local test configuration; it does not certify compatibility with a particular commercial IdP or replace a production-provider test.

## Browser integration acceptance checklist

- Verify discovery metadata and JWKS are reachable from the deployed browser origin over HTTPS.
- Verify Authorization Code + PKCE (S256) with exact redirect URI and a public client; no implicit grant or browser client secret.
- Verify the returned **access token** (not the ID token) is accepted by RFC 7662 introspection and has the configured issuer and API audience.
- Verify missing, expired, revoked and wrong-audience tokens are rejected by the API.
- Verify OWNER, ADMIN, INVESTIGATOR, VIEWER and INGESTOR behavior against the real identity provider subject values.
- Verify RP-initiated logout, provider SSO behavior and the optional token revocation endpoint; this frontend does not silently refresh tokens.
- Test the production reverse proxy, TLS, callback route fallback and CORS configuration before exposing the service.
