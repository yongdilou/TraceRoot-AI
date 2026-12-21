import { OAuth2Server, Events } from "oauth2-mock-server";

const port = Number(process.env.MOCK_OIDC_PORT || 8092);
const apiAudience = process.env.MOCK_OIDC_AUDIENCE || "https://traceroot-api.test";
const introspectionClientID = process.env.MOCK_INTROSPECTION_CLIENT_ID || "traceroot-resource-server";
const introspectionClientSecret = process.env.MOCK_INTROSPECTION_CLIENT_SECRET || "mock-introspection-secret";

const issuedAccessTokens = new Set();
const revokedTokens = new Set();
let currentSubject = "johndoe";
let introspectionUnavailable = false;

function decodeJwtPayload(token) {
  if (typeof token !== "string") return {};
  const parts = token.split(".");
  if (parts.length !== 3) return {};
  try {
    return JSON.parse(Buffer.from(parts[1], "base64url").toString("utf8"));
  } catch {
    return {};
  }
}

function requestBody(request) {
  return request && typeof request.body === "object" && request.body !== null
    ? request.body
    : {};
}

function sendJson(response, status, body) {
  response.statusCode = status;
  response.setHeader("Content-Type", "application/json; charset=utf-8");
  response.end(JSON.stringify(body));
}

const server = new OAuth2Server(undefined, undefined, {
  shouldIssuerUrlBeSuffixedWithATralingSlash: false,
});

await server.issuer.keys.generate("RS256");

// Access tokens receive the API audience. ID tokens already have the public
// SPA client identifier as audience and must retain it for oidc-client-ts validation.
server.service.on(Events.BeforeTokenSigning, (token) => {
  if (!token.payload.aud) token.payload.aud = apiAudience;
  token.payload.sub = currentSubject;
});

server.service.on(Events.BeforeResponse, (response) => {
  const body = response.body;
  if (body && typeof body === "object" && typeof body.access_token === "string") {
    issuedAccessTokens.add(body.access_token);
  }
});

let lastAuthorizationUsedPKCES256 = false;
let lastAuthorizationUsedResource = false;

server.service.on(Events.BeforeAuthorizeRedirect, (redirect, request) => {
  const authorizationURL = new URL(request.url || "/", server.issuer.url);
  const challenge = authorizationURL.searchParams.get("code_challenge") || "";
  const method = authorizationURL.searchParams.get("code_challenge_method");
  lastAuthorizationUsedPKCES256 = challenge.length > 0 && method === "S256";
  lastAuthorizationUsedResource = authorizationURL.searchParams.get("resource") === apiAudience;
  if (!lastAuthorizationUsedPKCES256 || !lastAuthorizationUsedResource) {
    redirect.url.searchParams.delete("code");
    redirect.url.searchParams.set("error", "invalid_request");
    redirect.url.searchParams.set(
      "error_description",
      "This test provider requires PKCE S256 and the configured RFC 8707 resource indicator.",
    );
  }
});

// The mock provider's built-in introspection/revocation handlers expose raw
// request streams to event hooks. Publish form-parsing custom handlers instead.
server.service.on(Events.BeforeWellKnownOpenIdConfiguration, (response) => {
  response.body.introspection_endpoint = server.issuer.url + "/__test/introspect";
  response.body.revocation_endpoint = server.issuer.url + "/__test/revoke";
});

server.service.addRoute("POST", "/__test/introspect", (request, response) => {
  if (introspectionUnavailable) {
    sendJson(response, 503, { error: "temporarily_unavailable" });
    return;
  }

  const authorization = request.headers.authorization || "";
  const expectedAuthorization = "Basic " + Buffer.from(
    introspectionClientID + ":" + introspectionClientSecret,
  ).toString("base64");

  if (authorization !== expectedAuthorization) {
    sendJson(response, 401, { error: "invalid_client" });
    return;
  }

  const token = requestBody(request).token;
  const claims = decodeJwtPayload(token);
  const expiresAt = Number(claims.exp || 0);
  const active = typeof token === "string"
    && issuedAccessTokens.has(token)
    && !revokedTokens.has(token)
    && expiresAt > Math.floor(Date.now() / 1000);

  sendJson(response, 200, {
    active,
    iss: server.issuer.url,
    aud: claims.aud || apiAudience,
    sub: claims.sub || currentSubject,
    exp: expiresAt,
    scope: claims.scope || "openid profile",
    client_id: "traceroot-web-e2e",
  });
});

server.service.addRoute("POST", "/__test/revoke", (request, response) => {
  const token = requestBody(request).token;
  if (typeof token === "string" && token.length > 0) revokedTokens.add(token);
  response.statusCode = 200;
  response.end();
});

// Test control endpoints exist only in this loopback-bound process. They let
// the browser suite switch identities and simulate provider outages.
server.service.addRoute("GET", "/__test/pkce-status", (_request, response) => {
  sendJson(response, 200, {
    valid: lastAuthorizationUsedPKCES256,
    resourceValid: lastAuthorizationUsedResource,
  });
});

server.service.addRoute("POST", "/__test/subject", (request, response) => {
  const requested = requestBody(request).sub;
  if (![
    "johndoe",
    "owner.e2e",
    "admin.e2e",
    "investigator.e2e",
    "viewer.e2e",
    "ingestor.e2e",
    "other-tenant.e2e",
  ].includes(requested)) {
    sendJson(response, 400, { error: "unsupported_test_subject" });
    return;
  }
  currentSubject = requested;
  sendJson(response, 200, { sub: currentSubject });
});

server.service.addRoute("POST", "/__test/introspection-outage", (request, response) => {
  introspectionUnavailable = requestBody(request).enabled === true;
  sendJson(response, 200, { unavailable: introspectionUnavailable });
});

await server.start(port, "127.0.0.1");
// Pin the issuer to the exact loopback host used by the browser and API.
server.issuer.url = "http://127.0.0.1:" + server.address().port;
console.log("Test-only OIDC provider listening at " + server.issuer.url);

async function shutdown() {
  await server.stop().catch(() => {});
  process.exit(0);
}
process.on("SIGINT", shutdown);
process.on("SIGTERM", shutdown);
