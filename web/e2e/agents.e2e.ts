import { createHash } from "node:crypto";
import type { APIRequestContext } from "@playwright/test";

import { OIDC_PORT } from "../playwright.config";
import { expect, openSettings, PASSWORD, test } from "./fixtures";

const agent = `http://localhost:${OIDC_PORT}`;
const verifier = "a-verifier-of-at-least-forty-three-characters-0123";

/** What an agent asks its person for, in the browser. */
const ask = (baseURL: string | undefined) =>
  new URLSearchParams({
    response_type: "code",
    client_id: `${agent}/agent.json`,
    redirect_uri: `${agent}/agent`,
    state: "st",
    scope: "read write",
    resource: `${baseURL}/mcp`,
    code_challenge: createHash("sha256").update(verifier).digest("base64url"),
    code_challenge_method: "S256",
  });

/** The agent's token for the code the browser brought back: its own request, with no session. */
async function trade(request: APIRequestContext, baseURL: string | undefined, code: string): Promise<string> {
  const res = await request.post("/api/auth/agents/token", {
    form: {
      grant_type: "authorization_code",
      client_id: `${agent}/agent.json`,
      code,
      redirect_uri: `${agent}/agent`,
      code_verifier: verifier,
      resource: `${baseURL}/mcp`,
    },
  });
  return (await res.json()).access_token;
}

/** Calls MCP as the agent holding token. */
const rpc = (request: APIRequestContext, token: string, method: string, params?: object) =>
  request.post("/mcp", {
    headers: { Authorization: `Bearer ${token}`, Accept: "application/json, text/event-stream" },
    data: { jsonrpc: "2.0", id: 1, method, params },
  });

// An AI agent sends its person to the app, signed out: they sign in, let it only read, and later disconnect it.
test("an AI agent connects by signing in, for what it was allowed, until disconnected", async ({ page, account, baseURL, request }) => {
  await openSettings(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();

  await page.goto(`/connect-agent?${ask(baseURL)}`);
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();

  await expect(page.getByText("Connect Test agent to kipitshare?")).toBeVisible();
  await expect(page.getByText(account.email)).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "See your files, shares and activity, without the links or passwords" })).toBeChecked();
  await page.getByRole("checkbox", { name: /^Make shares, change them and end them/ }).uncheck();
  await page.getByRole("button", { name: "Allow", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Back at the agent" })).toBeVisible();
  const back = new URL(page.url()).searchParams;
  expect(back.get("state")).toBe("st");

  const token = await trade(request, baseURL, back.get("code")!);
  const tools = () => rpc(request, token, "tools/list");
  const names = (await (await tools()).json()).result.tools.map((t: { name: string }) => t.name);
  expect(names).toEqual(["list_activity", "list_files", "list_shares"]);

  await page.goto("/");
  await openSettings(page);
  await page.getByRole("button", { name: "Disconnect Test agent" }).click();
  await expect(page.getByRole("button", { name: "Disconnect Test agent" })).toBeHidden();
  expect((await tools()).status()).toBe(401);
});

// In French, let make shares too: the agent gets a link, and the person alone finds its password, in the app.
test("an agent makes a share whose password only its person sees, in French", async ({ page, account, baseURL, request, phone }, info) => {
  await page.request.patch("/api/me", { data: { language: "fr" } });
  const name = `agent-${info.project.name}-${info.repeatEachIndex}-${Date.now()}.txt`;
  expect((await page.request.post(`/api/v1/files?name=${name}`, { data: Buffer.from("film") })).ok()).toBeTruthy();
  await page.goto(`/connect-agent?${ask(baseURL)}`);
  await expect(page.getByText(account.email)).toBeVisible();
  await expect(page.getByRole("checkbox", { name: "Voir vos fichiers, partages et activité, sans les liens ni les mots de passe" })).toBeChecked();
  await expect(page.getByRole("checkbox", { name: /^Créer des partages, les modifier et y mettre fin/ })).toBeChecked();
  await page.getByRole("button", { name: "Autoriser", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Back at the agent" })).toBeVisible();
  const token = await trade(request, baseURL, new URL(page.url()).searchParams.get("code")!);
  const call = async (tool: string, args: object) => {
    const res = await rpc(request, token, "tools/call", { name: tool, arguments: args });
    return (await res.json()).result.structuredContent;
  };
  const { files } = await call("list_files", { query: name });
  const made = await call("create_share", { fileIds: [files[0].id] });
  expect(made.link).toMatch(/\/d\/[\w-]{22}$/);
  expect(made.passwordAt).toBe(`${baseURL}/shares`);
  expect(JSON.stringify(made)).not.toMatch(/[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}/);

  await page.goto("/shares");
  const row = page.getByRole(phone ? "listitem" : "row").filter({ hasText: name });
  await row.getByRole("button", { name: /^Actions pour/ }).click();
  await page.getByRole("menuitem", { name: "Afficher le mot de passe" }).click();
  await expect(page.getByRole("dialog").getByText(/^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$/)).toBeVisible();
});
