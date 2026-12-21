import { defineConfig, devices } from "@playwright/test";

const oidcAuthority = "http://127.0.0.1:8092";

export default defineConfig({
  testDir: "./tests/e2e",
  testMatch: "**/*.spec.mjs",
  fullyParallel: false,
  workers: 1,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: "list",
  timeout: 45_000,
  expect: { timeout: 12_000 },
  use: {
    baseURL: "http://127.0.0.1:5173",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
  },
  projects: [
    {
      name: "chromium",
      use: { ...devices["Desktop Chrome"] },
    },
  ],
  webServer: [
    {
      command: "node tests/e2e/mock-oidc-provider.mjs",
      url: oidcAuthority + "/.well-known/openid-configuration",
      reuseExistingServer: !process.env.CI,
      timeout: 30_000,
      env: {
        ...process.env,
        MOCK_OIDC_PORT: "8092",
        MOCK_OIDC_AUDIENCE: "https://traceroot-api.test",
        MOCK_INTROSPECTION_CLIENT_ID: "traceroot-resource-server",
        MOCK_INTROSPECTION_CLIENT_SECRET: "mock-introspection-secret",
      },
    },
    {
      command: "npm run dev -- --host 127.0.0.1 --port 5173",
      url: "http://127.0.0.1:5173",
      reuseExistingServer: !process.env.CI,
      timeout: 30_000,
      env: {
        ...process.env,
        VITE_API_PROXY_TARGET: "http://127.0.0.1:8080",
        VITE_API_BASE_URL: "",
        VITE_OIDC_AUTHORITY: oidcAuthority,
        VITE_OIDC_CLIENT_ID: "traceroot-web-e2e",
        VITE_OIDC_REDIRECT_URI: "http://127.0.0.1:5173/auth/callback",
        VITE_OIDC_LOGOUT_REDIRECT_URI: "http://127.0.0.1:5173/",
        VITE_OIDC_SCOPE: "openid profile",
        VITE_OIDC_RESOURCE: "https://traceroot-api.test",
      },
    },
  ],
});
