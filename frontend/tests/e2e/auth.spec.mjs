import { expect, test } from "@playwright/test";

const issuer = "http://127.0.0.1:8092";
const audience = "https://traceroot-api.test";
const introspectionClientID = "traceroot-resource-server";
const introspectionClientSecret = "mock-introspection-secret";

function decodeJwtPayload(token) {
  return JSON.parse(Buffer.from(token.split(".")[1], "base64url").toString("utf8"));
}

async function postProviderControl(path, body) {
  const response = await fetch(issuer + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (!response.ok) throw new Error("Mock provider control failed: " + path + " (" + response.status + ")");
  return response.json();
}

async function setSubject(subject) {
  await postProviderControl("/__test/subject", { sub: subject });
}

async function setIntrospectionOutage(enabled) {
  await postProviderControl("/__test/introspection-outage", { enabled });
}

async function introspect(token) {
  const body = new URLSearchParams({ token, token_type_hint: "access_token" });
  const response = await fetch(issuer + "/__test/introspect", {
    method: "POST",
    headers: {
      "Content-Type": "application/x-www-form-urlencoded",
      Authorization: "Basic " + Buffer.from(introspectionClientID + ":" + introspectionClientSecret).toString("base64"),
    },
    body,
  });
  return { status: response.status, body: await response.json() };
}

async function revoke(token) {
  const body = new URLSearchParams({ token, token_type_hint: "access_token" });
  const response = await fetch(issuer + "/__test/revoke", {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body,
  });
  expect(response.status).toBe(200);
}

async function signIn(page, subject, capturedTokens) {
  await setSubject(subject);
  await page.goto("/");
  await page.getByRole("button", { name: "Continue with identity provider" }).click();
  await expect(page.locator(".signed-in")).toContainText(subject);
  await expect(page.locator(".status-pill")).toContainText("API Online");

  const pkceStatus = await fetch(issuer + "/__test/pkce-status").then((response) => response.json());
  expect(pkceStatus.valid, "the authorization request must use a non-empty PKCE S256 challenge").toBe(true);
  expect(
    pkceStatus.resourceValid,
    "the authorization request must carry the configured RFC 8707 API resource indicator",
  ).toBe(true);

  const token = capturedTokens.find(Boolean);
  expect(token, "the SPA should send a bearer access token to its API").toBeTruthy();
  return token;
}

function captureAccessTokens(page) {
  const tokens = [];
  page.on("request", async (request) => {
    if (!request.url().includes("/api/v1/")) return;
    const authorization = (await request.allHeaders()).authorization || "";
    if (authorization.startsWith("Bearer ")) tokens.push(authorization.slice(7));
  });
  return tokens;
}

async function createProject(page, suffix) {
  const key = "oidc-e2e-" + suffix;
  await page.locator("#project-key").fill(key);
  await page.locator("#project-name").fill("OIDC E2E " + suffix);
  await page.getByRole("button", { name: "Create project" }).click();
  await expect(page.locator(".message.success")).toContainText("Project registered.");
  await expect(page.locator("#members")).toContainText("OWNER");
  return key;
}

async function updateMemberRole(page, projectID, token, subject, role) {
  return page.evaluate(async ({ projectID, token, subject, role }) => {
    const response = await fetch(
      "/api/v1/projects/" + projectID + "/members/" + encodeURIComponent(subject),
      {
        method: "PUT",
        headers: {
          Authorization: "Bearer " + token,
          "Content-Type": "application/json",
        },
        body: JSON.stringify({ role }),
      },
    );
    let body = null;
    try { body = await response.json(); } catch {}
    return {
      status: response.status,
      body,
      requestID: response.headers.get("X-Request-ID") || "",
    };
  }, { projectID, token, subject, role });
}

async function apiRequest(page, token, method, path, body, extraHeaders = {}) {
  return page.evaluate(async ({ token, method, path, body, extraHeaders }) => {
    const headers = { Authorization: "Bearer " + token, ...extraHeaders };
    if (body !== undefined) headers["Content-Type"] = "application/json";
    const response = await fetch(path, {
      method,
      headers,
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    let responseBody = null;
    try { responseBody = await response.json(); } catch {}
    return {
      status: response.status,
      body: responseBody,
      requestID: response.headers.get("X-Request-ID") || "",
    };
  }, { token, method, path, body, extraHeaders });
}

test("real OIDC PKCE login, API introspection, project membership, and viewer isolation", async ({ page }) => {
  const tokens = captureAccessTokens(page);
  const ownerToken = await signIn(page, "johndoe", tokens);
  const accessClaims = decodeJwtPayload(ownerToken);

  expect(accessClaims.iss).toBe(issuer);
  expect(accessClaims.aud).toBe(audience);
  expect(accessClaims.sub).toBe("johndoe");

  const active = await introspect(ownerToken);
  expect(active.status).toBe(200);
  expect(active.body).toMatchObject({
    active: true,
    iss: issuer,
    aud: audience,
    sub: "johndoe",
  });
  expect(active.body.exp).toBeGreaterThan(Math.floor(Date.now() / 1000));

  const suffix = String(Date.now());
  const projectKey = await createProject(page, suffix);
  const projectID = await page.locator("#project-select").inputValue();
  expect(projectID).toMatch(/^[0-9a-f-]{36}$/i);

  const viewerSubject = "viewer.e2e";
  await page.locator("#member-subject").fill(viewerSubject);
  await page.locator("#member-role").selectOption("VIEWER");
  await page.getByRole("button", { name: "Grant / update access" }).click();
  await expect(page.locator("#members .member-list")).toContainText(viewerSubject);
  const viewerGrantAudit = await apiRequest(
    page, ownerToken, "GET",
    "/api/v1/projects/" + projectID + "/members/" + viewerSubject + "/events",
  );
  expect(viewerGrantAudit.status).toBe(200);
  expect(viewerGrantAudit.body.items[0]).toMatchObject({
    event_type: "GRANTED",
    subject: viewerSubject,
    new_role: "VIEWER",
    new_status: "ACTIVE",
    actor_subject: "johndoe",
  });

  await page.locator("#member-subject").fill("admin.e2e");
  await page.locator("#member-role").selectOption("ADMIN");
  await page.getByRole("button", { name: "Grant / update access" }).click();
  await expect(page.locator("#members .member-list")).toContainText("admin.e2e");

  // RP-initiated logout attempts RFC 7009 revocation before returning to the
  // local sign-in page. The mock provider tracks revocation in introspection.
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();
  const revoked = await introspect(ownerToken);
  expect(revoked.status).toBe(200);
  expect(revoked.body.active).toBe(false);

  const adminTokens = captureAccessTokens(page);
  const adminToken = await signIn(page, "admin.e2e", adminTokens);
  expect(decodeJwtPayload(adminToken).sub).toBe("admin.e2e");

  const adminCannotGrantOwner = await updateMemberRole(
    page, projectID, adminToken, "escalation.e2e", "OWNER",
  );
  expect(adminCannotGrantOwner.status, "ADMIN must not elevate another member to OWNER").toBe(403);

  const adminCannotModifyOwner = await updateMemberRole(
    page, projectID, adminToken, "johndoe", "VIEWER",
  );
  expect(adminCannotModifyOwner.status, "ADMIN must not change an existing OWNER membership").toBe(403);

  const adminCanGrantInvestigator = await updateMemberRole(
    page, projectID, adminToken, "investigator.e2e", "INVESTIGATOR",
  );
  expect(adminCanGrantInvestigator.status, "ADMIN should still manage ordinary project roles").toBe(200);
  expect(adminCanGrantInvestigator.body.role).toBe("INVESTIGATOR");
  expect(adminCanGrantInvestigator.requestID).toBeTruthy();
  const investigatorAudit = await apiRequest(
    page, adminToken, "GET",
    "/api/v1/projects/" + projectID + "/members/investigator.e2e/events",
  );
  expect(investigatorAudit.status).toBe(200);
  expect(investigatorAudit.body.items[0]).toMatchObject({
    event_type: "GRANTED",
    subject: "investigator.e2e",
    new_role: "INVESTIGATOR",
    actor_subject: "admin.e2e",
    request_id: adminCanGrantInvestigator.requestID,
  });
  const projectCorrelation = await apiRequest(
    page, adminToken, "GET",
    "/api/v1/projects/" + projectID + "/audit-events?request_id=" + encodeURIComponent(adminCanGrantInvestigator.requestID),
  );
  expect(projectCorrelation.status).toBe(200);
  expect(projectCorrelation.body.correlation_semantics).toBe("REQUEST_ID_MATCH_ONLY");
  expect(projectCorrelation.body.items).toHaveLength(1);
  expect(projectCorrelation.body.items[0]).toMatchObject({
    source: "PROJECT_MEMBERSHIP",
    resource_type: "PROJECT_MEMBER",
    resource_id: "investigator.e2e",
    event_type: "GRANTED",
    actor_subject: "admin.e2e",
    request_id: adminCanGrantInvestigator.requestID,
  });
  expect(projectCorrelation.body.items[0]).not.toHaveProperty("payload");

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();
  expect((await introspect(adminToken)).body.active).toBe(false);

  const viewerTokens = captureAccessTokens(page);
  const viewerToken = await signIn(page, viewerSubject, viewerTokens);
  expect(decodeJwtPayload(viewerToken).sub).toBe(viewerSubject);

  await expect(page.locator("#project-select")).toContainText(projectKey);
  await expect(page.locator("#members .message.error")).toContainText(/permission|permit|forbidden/i);
  await expect(page.getByRole("button", { name: "Grant / update access" })).toHaveCount(0);
  const viewerCannotManageMembers = await updateMemberRole(
    page, projectID, viewerToken, "viewer-escalation.e2e", "INVESTIGATOR",
  );
  expect(viewerCannotManageMembers.status, "VIEWER must not mutate project membership").toBe(403);
  const viewerCannotReadAudit = await apiRequest(
    page, viewerToken, "GET",
    "/api/v1/projects/" + projectID + "/members/" + viewerSubject + "/events",
  );
  expect(viewerCannotReadAudit.status, "VIEWER must not read membership audit history").toBe(403);
  const viewerCannotReadProjectAudit = await apiRequest(
    page, viewerToken, "GET",
    "/api/v1/projects/" + projectID + "/audit-events?request_id=" + encodeURIComponent(adminCanGrantInvestigator.requestID),
  );
  expect(viewerCannotReadProjectAudit.status, "VIEWER must not read the project-wide audit correlation view").toBe(403);
  await expect(page.locator(".signed-in")).toContainText(viewerSubject);
});

test("all five project roles enforce read, write, ingest, member, and tenant boundaries", async ({ page }) => {
  const ownerTokens = captureAccessTokens(page);
  const systemAdminToken = await signIn(page, "johndoe", ownerTokens);
  const projectKey = await createProject(page, "role-matrix-" + Date.now());
  const projectID = await page.locator("#project-select").inputValue();
  expect(projectID).toMatch(/^[0-9a-f-]{36}$/i);

  const secondProjectResponse = await apiRequest(
    page,
    systemAdminToken,
    "POST",
    "/api/v1/projects",
    { key: "isolated-" + Date.now(), name: "Isolated role-matrix project" },
  );
  expect(secondProjectResponse.status).toBe(201);
  const secondProjectID = secondProjectResponse.body.id;
  expect(secondProjectID).toMatch(/^[0-9a-f-]{36}$/i);
  expect(secondProjectID).not.toBe(projectID);

  const correlationRequestID = "cross-ledger-" + Date.now();
  const correlationMember = await apiRequest(
    page, systemAdminToken, "PUT",
    "/api/v1/projects/" + projectID + "/members/correlation-member.e2e",
    { role: "VIEWER" },
    { "X-Request-ID": correlationRequestID },
  );
  expect(correlationMember.status).toBe(200);

  const roleFixtures = [
    { subject: "owner.e2e", role: "OWNER" },
    { subject: "admin.e2e", role: "ADMIN" },
    { subject: "investigator.e2e", role: "INVESTIGATOR" },
    { subject: "viewer.e2e", role: "VIEWER" },
    { subject: "ingestor.e2e", role: "INGESTOR" },
  ];
  for (const fixture of roleFixtures) {
    const grant = await updateMemberRole(
      page, projectID, systemAdminToken, fixture.subject, fixture.role,
    );
    expect(grant.status, "system admin should provision " + fixture.role).toBe(200);
  }
  const isolatedTenantGrant = await updateMemberRole(
    page, secondProjectID, systemAdminToken, "other-tenant.e2e", "VIEWER",
  );
  expect(isolatedTenantGrant.status).toBe(200);

  const investigationCreate = await apiRequest(
    page,
    systemAdminToken,
    "POST",
    "/api/v1/projects/" + projectID + "/investigations",
    {
      title: "Cross-tenant resource authorization",
      problem_statement: "Verify investigation resource identifiers remain scoped to their owning project.",
    },
    { "X-Request-ID": correlationRequestID },
  );
  expect(investigationCreate.status, "create an investigation resource for the tenant-boundary test").toBe(201);
  const investigationID = investigationCreate.body.id;
  expect(investigationID).toMatch(/^[0-9a-f-]{36}$/i);

  const claimCreate = await apiRequest(
    page,
    systemAdminToken,
    "POST",
    "/api/v1/projects/" + projectID + "/claims",
    {
      claim_key: "cross-tenant-resource-authorization",
      claim_type: "UNKNOWN",
      statement: "Claim resource identifiers must remain scoped to their owning project.",
      scope: {},
      conditions: [],
    },
    { "X-Request-ID": correlationRequestID },
  );
  expect(claimCreate.status, "create a Claim resource for the tenant-boundary test").toBe(201);
  const claimID = claimCreate.body.id;
  expect(claimID).toMatch(/^[0-9a-f-]{36}$/i);

  const correlatedEvents = await apiRequest(
    page, systemAdminToken, "GET",
    "/api/v1/projects/" + projectID + "/audit-events?request_id=" + encodeURIComponent(correlationRequestID),
  );
  expect(correlatedEvents.status).toBe(200);
  expect(correlatedEvents.body.correlation_semantics).toBe("REQUEST_ID_MATCH_ONLY");
  expect(correlatedEvents.body.items.map((item) => item.source).sort()).toEqual([
    "CLAIM", "INVESTIGATION", "PROJECT_MEMBERSHIP",
  ]);
  for (const item of correlatedEvents.body.items) {
    expect(item.request_id).toBe(correlationRequestID);
    expect(item).not.toHaveProperty("payload");
  }

  // Project listing is membership-scoped. The second project deliberately has
  // no memberships for any of the five role identities.
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();

  const expectations = {
    OWNER:          { read: 200, write: 201, ingest: 200, members: 200, audit: 200 },
    ADMIN:          { read: 200, write: 201, ingest: 200, members: 200, audit: 200 },
    INVESTIGATOR:   { read: 200, write: 201, ingest: 403, members: 403, audit: 403 },
    VIEWER:         { read: 200, write: 403, ingest: 403, members: 403, audit: 403 },
    INGESTOR:       { read: 403, write: 403, ingest: 200, members: 403, audit: 403 },
  };
  let ingestSequence = 0;
  let investigatorRepositoryID = "";

  for (const fixture of roleFixtures) {
    const tokens = captureAccessTokens(page);
    const token = await signIn(page, fixture.subject, tokens);
    const expected = expectations[fixture.role];

    const read = await apiRequest(
      page, token, "GET", "/api/v1/projects/" + projectID,
    );
    expect(read.status, fixture.role + " read permission").toBe(expected.read);

    const crossProjectRead = await apiRequest(
      page, token, "GET", "/api/v1/projects/" + secondProjectID,
    );
    expect(crossProjectRead.status, fixture.role + " must not read a non-member project").toBe(403);

    const projectList = await apiRequest(page, token, "GET", "/api/v1/projects");
    expect(projectList.status).toBe(200);
    const visibleIDs = (projectList.body.items || []).map(item => item.id);
    expect(visibleIDs, fixture.role + " project listing must remain membership-scoped").toContain(projectID);
    expect(visibleIDs, fixture.role + " project listing must not disclose another tenant").not.toContain(secondProjectID);

    const repositoryName = "role-" + fixture.role.toLowerCase() + "-" + Date.now();
    const write = await apiRequest(
      page,
      token,
      "POST",
      "/api/v1/projects/" + projectID + "/repositories",
      {
        name: repositoryName,
        remote_url: "https://github.com/traceroot-e2e/" + repositoryName,
        default_branch: "main",
      },
    );
    expect(write.status, fixture.role + " write permission").toBe(expected.write);
    if (fixture.role === "INVESTIGATOR") {
      investigatorRepositoryID = write.body.id;
      expect(investigatorRepositoryID).toMatch(/^[0-9a-f-]{36}$/i);
    }

    const traceKey = (BigInt(Date.now()) * 100n + BigInt(++ingestSequence)).toString(16);
    const traceId = traceKey.padStart(32, "0").slice(-32);
    const spanId = traceKey.padStart(16, "0").slice(-16);
    const ingest = await apiRequest(
      page,
      token,
      "POST",
      "/api/v1/otel/v1/traces",
      {
        resourceSpans: [{
          resource: {
            attributes: [{ key: "service.name", value: { stringValue: "role-matrix" } }],
          },
          scopeSpans: [{
            scope: { name: "role-matrix-e2e" },
            spans: [{
              traceId,
              spanId,
              name: "authorization-matrix",
              kind: 1,
              startTimeUnixNano: "1766000000000000000",
              endTimeUnixNano: "1766000000000001000",
            }],
          }],
        }],
      },
      { "X-TraceRoot-Project-ID": projectID },
    );
    expect(ingest.status, fixture.role + " ingest permission").toBe(expected.ingest);

    const audit = await apiRequest(
      page, token, "GET",
      "/api/v1/projects/" + projectID + "/audit-events?request_id=" + encodeURIComponent(correlationRequestID),
    );
    expect(audit.status, fixture.role + " project audit correlation permission").toBe(expected.audit);

    const members = await apiRequest(
      page, token, "GET", "/api/v1/projects/" + projectID + "/members",
    );
    expect(members.status, fixture.role + " member-management permission").toBe(expected.members);

    await page.getByRole("button", { name: "Sign out" }).click();
    await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();
  }

  // A user who belongs only to project B must not reach a project A
  // repository by guessing or obtaining its resource identifier.
  const isolatedTokens = captureAccessTokens(page);
  const isolatedToken = await signIn(page, "other-tenant.e2e", isolatedTokens);
  expect((await apiRequest(
    page, isolatedToken, "GET", "/api/v1/projects/" + secondProjectID,
  )).status).toBe(200);
  expect((await apiRequest(
    page, isolatedToken, "GET", "/api/v1/projects/" + projectID,
  )).status).toBe(403);
  expect((await apiRequest(
    page, isolatedToken, "GET",
    "/api/v1/projects/" + projectID + "/audit-events?request_id=" + encodeURIComponent(correlationRequestID),
  )).status, "project correlation events must remain tenant scoped").toBe(403);
  expect((await apiRequest(
    page, isolatedToken, "GET", "/api/v1/repositories/" + investigatorRepositoryID,
  )).status, "repository-ID routes must resolve the owning project before authorizing").toBe(403);
  expect((await apiRequest(
    page, isolatedToken, "GET", "/api/v1/investigations/" + investigationID,
  )).status, "investigation-ID routes must resolve the owning project before authorizing").toBe(403);
  expect((await apiRequest(
    page, isolatedToken, "GET", "/api/v1/claims/" + claimID,
  )).status, "claim-ID routes must resolve the owning project before authorizing").toBe(403);
  const isolatedProjectList = await apiRequest(page, isolatedToken, "GET", "/api/v1/projects");
  const isolatedVisibleIDs = (isolatedProjectList.body.items || []).map(item => item.id);
  expect(isolatedVisibleIDs).toContain(secondProjectID);
  expect(isolatedVisibleIDs).not.toContain(projectID);
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();

  // Revoke a Viewer while its previously issued access token is still valid.
  // The next protected request must be denied without waiting for token expiry.
  const adminTokens = captureAccessTokens(page);
  const adminToken = await signIn(page, "admin.e2e", adminTokens);
  const revokeViewer = await apiRequest(
    page,
    adminToken,
    "DELETE",
    "/api/v1/projects/" + projectID + "/members/viewer.e2e",
  );
  expect(revokeViewer.status, "ADMIN can revoke a non-privileged membership").toBe(204);
  expect(revokeViewer.requestID).toBeTruthy();
  const viewerHistory = await apiRequest(
    page, adminToken, "GET",
    "/api/v1/projects/" + projectID + "/members/viewer.e2e/events",
  );
  expect(viewerHistory.status).toBe(200);
  expect(viewerHistory.body.items).toHaveLength(2);
  expect(viewerHistory.body.items[0]).toMatchObject({
    event_type: "REVOKED",
    previous_role: "VIEWER",
    new_role: "VIEWER",
    previous_status: "ACTIVE",
    new_status: "REVOKED",
    actor_subject: "admin.e2e",
    request_id: revokeViewer.requestID,
  });
  expect(viewerHistory.body.items[1]).toMatchObject({
    event_type: "GRANTED",
    new_role: "VIEWER",
    actor_subject: "johndoe",
  });
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();

  const viewerTokens = captureAccessTokens(page);
  const viewerToken = await signIn(page, "viewer.e2e", viewerTokens);
  const afterRevocation = await apiRequest(
    page, viewerToken, "GET", "/api/v1/projects/" + projectID,
  );
  expect(afterRevocation.status, "membership revocation must take effect on the very next request").toBe(403);
  const afterRevocationList = await apiRequest(page, viewerToken, "GET", "/api/v1/projects");
  expect((afterRevocationList.body.items || []).map(item => item.id)).not.toContain(projectID);

  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();
});

test("identity-provider outage returns 503 without clearing the SPA session; revoked access returns 401", async ({ page }) => {
  const tokens = captureAccessTokens(page);
  const accessToken = await signIn(page, "johndoe", tokens);
  await createProject(page, String(Date.now()));

  await setIntrospectionOutage(true);
  await page.locator("#members").getByRole("button", { name: "Refresh members" }).click();
  await expect(page.locator("#members .message.error")).toContainText("identity provider could not validate");
  await expect(page.locator(".signed-in")).toContainText("johndoe");

  await setIntrospectionOutage(false);
  await revoke(accessToken);
  await page.locator("#members").getByRole("button", { name: "Refresh members" }).click();
  await expect(page.getByRole("button", { name: "Continue with identity provider" })).toBeVisible();
  await expect(page.locator(".auth-card .message.error")).toContainText("API rejected this access token");
});
