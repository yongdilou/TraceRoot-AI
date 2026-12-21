import { UserManager, WebStorageStateStore } from "oidc-client-ts";
import type { User } from "oidc-client-ts";

const authority = (import.meta.env.VITE_OIDC_AUTHORITY ?? "").trim();
const clientId = (import.meta.env.VITE_OIDC_CLIENT_ID ?? "").trim();
const redirectUri = (import.meta.env.VITE_OIDC_REDIRECT_URI ?? "").trim()
  || window.location.origin + "/auth/callback";
const postLogoutRedirectUri = (import.meta.env.VITE_OIDC_LOGOUT_REDIRECT_URI ?? "").trim()
  || window.location.origin + "/";
const requestedScope = (import.meta.env.VITE_OIDC_SCOPE ?? "").trim() || "openid profile";
const resource = (import.meta.env.VITE_OIDC_RESOURCE ?? "").trim();

function isLoopbackHost(hostname: string): boolean {
  return ["localhost", "127.0.0.1", "::1", "[::1]"].includes(hostname);
}

function isSecureProvider(value: string): boolean {
  try {
    const parsed = new URL(value);
    return parsed.protocol === "https:"
      || (parsed.protocol === "http:" && isLoopbackHost(parsed.hostname));
  } catch {
    return false;
  }
}

function isSafeAppRedirect(value: string): boolean {
  try {
    const parsed = new URL(value, window.location.origin);
    if (parsed.origin !== window.location.origin) return false;
    return parsed.protocol === "https:"
      || (parsed.protocol === "http:" && isLoopbackHost(parsed.hostname));
  } catch {
    return false;
  }
}

export const oidcConfigured = Boolean(
  authority && clientId && isSecureProvider(authority)
  && isSafeAppRedirect(redirectUri) && isSafeAppRedirect(postLogoutRedirectUri),
);
export const oidcCallbackPath = (() => {
  try {
    return new URL(redirectUri, window.location.origin).pathname;
  } catch {
    return "/auth/callback";
  }
})();

const manager = oidcConfigured
  ? new UserManager({
      authority,
      client_id: clientId,
      redirect_uri: redirectUri,
      post_logout_redirect_uri: postLogoutRedirectUri,
      response_type: "code",
      disablePKCE: false,
      scope: requestedScope,
      ...(resource ? { resource } : {}),
      automaticSilentRenew: false,
      monitorSession: false,
      loadUserInfo: false,
      filterProtocolClaims: true,
      // Tokens and protocol state are isolated to this browser tab's session.
      userStore: new WebStorageStateStore({ store: window.sessionStorage }),
      stateStore: new WebStorageStateStore({ store: window.sessionStorage }),
    })
  : null;

function requireManager(): UserManager {
  if (!manager) {
    throw new Error("OIDC is not configured. Set the VITE_OIDC_* frontend environment variables.");
  }
  return manager;
}

export function isOidcCallback(): boolean {
  return window.location.pathname === oidcCallbackPath;
}

export async function getOidcUser(): Promise<User | null> {
  if (!manager) return null;
  return manager.getUser();
}

export async function startOidcSignIn(): Promise<void> {
  const returnTo = window.location.pathname + window.location.search + window.location.hash;
  const safeReturnTo = returnTo.startsWith("/") && !returnTo.startsWith("//") ? returnTo : "/";
  await requireManager().signinRedirect({
    state: { returnTo: safeReturnTo },
    ...(resource ? { resource } : {}),
  });
}

export async function completeOidcSignIn(): Promise<User> {
  const user = await requireManager().signinRedirectCallback();
  if (!user.access_token || user.expired) {
    throw new Error("The identity provider returned an expired or empty access token.");
  }
  return user;
}

export function getPostSigninReturnTo(user: User): string {
  const state = user.state as { returnTo?: unknown } | undefined;
  const target = state?.returnTo;
  return typeof target === "string" && target.startsWith("/") && !target.startsWith("//")
    ? target
    : "/";
}

export async function startOidcSignOut(): Promise<void> {
  const oidc = requireManager();
  // Revocation is best-effort because some providers omit a revocation endpoint
  // or do not allow browser CORS. RP-initiated logout must still proceed.
  try {
    await oidc.revokeTokens(["access_token", "refresh_token"]);
  } catch {
    // The backend still validates token activity and expiry on every request.
  }
  await oidc.signoutRedirect();
}

export async function clearOidcUser(): Promise<void> {
  if (manager) await manager.removeUser();
}
