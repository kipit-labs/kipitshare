import type { Account, AuthState as AccountsState } from "@kipit-labs/accounts";

export { isAdmin } from "@kipit-labs/accounts";

export class ApiError extends Error {
  readonly status: number;
  /** Names the error for the UI, which shows errors.<code> in its language. */
  readonly code?: string;
  /** Values the message for code is built from, e.g. a length limit. */
  readonly params?: Record<string, string | number>;

  constructor(status: number, message: string, code?: string, params?: Record<string, string | number>) {
    super(message);
    this.status = status;
    this.code = code;
    this.params = params;
  }
}

/** The ApiError a failed response carries. */
export async function apiError(res: Response): Promise<ApiError> {
  let body: { error?: string; code?: string; params?: Record<string, string | number> } = {};
  try {
    body = await res.json();
  } catch {
    // Non-JSON error body.
  }
  return new ApiError(res.status, body.error ?? res.statusText, body.code, body.params);
}

/** A request to the API, path under /api; a failure throws ApiError. */
export async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body) headers.set("Content-Type", "application/json");
  const res = await fetch(`/api${path}`, { ...init, headers, credentials: "same-origin" });
  if (!res.ok) throw await apiError(res);
  return res.status === 204 ? (undefined as T) : ((await res.json()) as T);
}

/** The accounts package's requests, made by request so they throw ApiError: url is the full path, /api included. */
export const fetcher = <T>(url: string, init: RequestInit) => request<T>(url.replace(/^\/api/, ""), init);

/** The account of the accounts module: kipitshare adds no field of its own yet. */
export type User = Account;

/** The accounts module's state; oidc is the provider's issuer, when there is one, account its account page when it is
 * kipitid. */
export type AuthState = AccountsState<User> & { oidc?: string; account?: string };

/** A file of the library; path is relative to it, folders included. */
export type LibraryFile = {
  id: string;
  path: string;
  size: number;
  mtime: string;
  origin: "upload" | "drop";
  createdAt: string;
  missingAt?: string;
  /** Its shares not ended. */
  shares: number;
};

export type ShareState = "active" | "ended" | "missing" | "locked";
export type EndReason = "limit" | "expired" | "revoked" | "file_deleted";

/** A share: a link to one file. name is what the recipient sees, the display name or the file's. */
export type Share = {
  id: string;
  url: string;
  name: string;
  displayName: string;
  state: ShareState;
  endReason?: EndReason;
  downloads: number;
  maxDownloads: number | null;
  password: boolean;
  expiresAt: string;
  endedAt?: string;
  deleteFileOnEnd: boolean;
  failedAttempts: number;
  createdAt: string;
  file: { id: string; path: string; size: number; origin: "upload" | "drop"; missingAt?: string };
};

/** What a new share asks for; expiresIn in seconds. */
export type NewShare = {
  fileId: string;
  password?: string;
  maxDownloads?: number;
  expiresIn: number;
  deleteFileOnEnd: boolean;
  displayName?: string;
};

/** A resumable upload of the signed-in user's, not whole yet. */
export type PendingUpload = { id: string; name: string; length: number; offset: number; createdAt: string; updatedAt: string };

export const api = {
  authState: () => request<AuthState>("/auth/state"),
  files: () => request<LibraryFile[]>("/v1/files"),
  deleteFile: (id: string) => request<void>(`/v1/files/${id}`, { method: "DELETE" }),
  uploads: () => request<PendingUpload[]>("/v1/uploads"),
  cancelUpload: (id: string) => request<void>(`/v1/uploads/${id}`, { method: "DELETE" }),
  shares: () => request<Share[]>("/v1/shares?state=all"),
  createShare: (s: NewShare) => request<Share>("/v1/shares", { method: "POST", body: JSON.stringify(s) }),
  revokeShare: (id: string) => request<void>(`/v1/shares/${id}`, { method: "DELETE" }),
};
