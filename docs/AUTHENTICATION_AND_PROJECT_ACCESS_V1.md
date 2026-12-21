# Authentication and project authorization V1

## Security boundary

The API is a resource server. Interactive login, authorization-code flow, MFA, refresh-token handling and account recovery belong to the configured identity provider or frontend client. The backend accepts OAuth2 bearer access tokens and validates each request through an RFC 7662 token-introspection endpoint.

A protected request is accepted only when all of these checks pass:

1. The bearer token is active at the configured introspection endpoint.
2. The introspection result has the exact configured issuer and audience.
3. The token has a future expiration and is not before its \`nbf\` time.
4. The verified subject has an ACTIVE membership in the project that owns the requested resource, with a role that permits the operation.

The API does not trust user, email, role, project or identity headers supplied by callers. The only project header is \`X-TraceRoot-Project-ID\` on the OTLP ingest route; it is a project selector, and membership/role authorization is still performed after the bearer token is validated.

Introspection is performed on every request; there is no local token cache. Revocation therefore takes effect according to the identity provider's introspection result rather than a TraceRoot cache TTL. The tradeoff is an identity-provider network dependency and additional request latency. If introspection or project authorization is unavailable, protected routes fail closed.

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

- The frontend does not implement the interactive OIDC login/callback flow; it must obtain access tokens from an external OIDC/OAuth2 client and send them as bearer tokens.
- This version does not include organization/group synchronization, SCIM, invitation emails or a user directory.
- System administrators are configured as exact subject IDs and require an application restart to change.
- Introspection requires the identity provider to be reachable for every protected API request.
- Database membership permissions are enforced by the API layer and database constraints; deployment must still restrict direct database credentials to trusted operators and the backend service.
- This is not yet an independent security audit or a live-provider integration test. Configure and test against the intended identity provider before production rollout.
