import { defineConfig, devices } from "@playwright/test";

// E2E_PORT moves the servers when 8097 is taken (another checkout running its tests); the sign-in and mail ones follow. Not
// kipitfit's (8092), kipitrek's (8091) nor kipitid's (8093), whose suites may run at the same time.
const port = Number(process.env.E2E_PORT ?? 8097);
export const OIDC_PORT = port - 5400;
export const SETUP_TOKEN = "e2e-setup-token";
/** A second kipitshare, sending email (to e2e/mail.mjs, which keeps it in MAILBOX), for what goes by a mailed link. */
export const MAIL_APP = `http://localhost:${OIDC_PORT + 1}`;
const SMTP_PORT = OIDC_PORT + 2;
export const MAILBOX = "e2e-mailbox";

// UI tests drive the real app (Go binary, embedded build, SQLite) in a real browser: WebKit at phone size, as on the
// iPhone, and Chromium at desktop size. Run them with `make e2e`, which builds bin/kipitshare first. Each run starts the
// server on a fresh database; the setup project makes its admin through the setup page first.
export default defineConfig({
  testDir: "e2e",
  testMatch: "*.e2e.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: 0, // a flaky test is a bug to fix, not to retry
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: `http://localhost:${port}`,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "setup", testMatch: "setup.e2e.ts", use: { ...devices["Desktop Chrome"] } },
    { name: "iphone", testIgnore: "setup.e2e.ts", dependencies: ["setup"], use: { ...devices["iPhone 13"] } },
    { name: "desktop", testIgnore: "setup.e2e.ts", dependencies: ["setup"], use: { ...devices["Desktop Chrome"] } },
  ],
  webServer: [
    // A fake kipitid (e2e/oidc.mjs) to sign in at, next to passwords.
    { command: `exec node e2e/oidc.mjs ${OIDC_PORT} http://localhost:${port}`, port: OIDC_PORT, reuseExistingServer: false },
    {
      command: "rm -rf e2e-data && exec ../bin/kipitshare",
      url: `http://localhost:${port}/api/health`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        KIPITSHARE_ADDR: `:${port}`,
        KIPITSHARE_DATA_DIR: "e2e-data",
        KIPITSHARE_APP_URL: `http://localhost:${port}`,
        KIPITSHARE_SETUP_TOKEN: SETUP_TOKEN,
        KIPITSHARE_OIDC_ISSUER: `http://localhost:${OIDC_PORT}`,
        KIPITSHARE_OIDC_CLIENT_ID: "kipitshare",
        KIPITSHARE_OIDC_CLIENT_SECRET: "e2e-oidc-secret-0123456789abcdef",
        // Turns on authenticator apps (TOTP), which admins need for the admin pages.
        KIPITSHARE_SECRET_KEY: "e2e-secret-key-0123456789abcdef0123456789",
        // Each test's browsers send an address of their own (e2e/fixtures.ts).
        KIPITSHARE_REAL_IP_HEADER: "X-Real-IP",
        KIPITSHARE_TRUSTED_PROXIES: "127.0.0.1,::1",
        // Uploads go in 1 MiB PATCHes, so a few MB is enough to pause one halfway (e2e/library.e2e.ts).
        KIPITSHARE_CHUNK_MAX: "1048576",
      },
    },
    { command: `exec node e2e/mail.mjs ${SMTP_PORT} ${MAILBOX}`, port: SMTP_PORT, reuseExistingServer: false },
    {
      command: "rm -rf e2e-mail-data && exec ../bin/kipitshare",
      url: `${MAIL_APP}/api/health`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        KIPITSHARE_ADDR: `:${OIDC_PORT + 1}`,
        KIPITSHARE_DATA_DIR: "e2e-mail-data",
        KIPITSHARE_APP_URL: MAIL_APP,
        KIPITSHARE_SETUP_TOKEN: SETUP_TOKEN,
        KIPITSHARE_REGISTRATION_ENABLED: "true",
        KIPITSHARE_ADMIN_MFA: "false", // its admin has no second factor (e2e/audit.e2e.ts)
        KIPITSHARE_REAL_IP_HEADER: "X-Real-IP",
        KIPITSHARE_TRUSTED_PROXIES: "127.0.0.1,::1",
        KIPITSHARE_SMTP_HOST: "127.0.0.1",
        KIPITSHARE_SMTP_PORT: String(SMTP_PORT),
        KIPITSHARE_SMTP_SECURITY: "none",
        KIPITSHARE_SMTP_FROM: "kipitshare@e2e.test",
      },
    },
  ],
});
