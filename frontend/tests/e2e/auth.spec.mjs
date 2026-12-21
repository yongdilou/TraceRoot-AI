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
    return { status: response.status, body };
  }, { projectID, token, subject, role });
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
  await expect(page.locator(".signed-in")).toContainText(viewerSubject);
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
