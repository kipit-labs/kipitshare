import type { Account, AuthState as AccountsState } from "@kipit-labs/accounts";
import type { AppTheme } from "@kipit-labs/kipitidy/app-theme";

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

/** The account of the accounts module; picture is the version of the one they have at kipitid, if any, avatarId
 * their id there, which their generated avatar is drawn from. */
export type User = Account & { picture?: string; avatarId?: string };

/** Where u's picture is; undefined without one: the generated avatar shows. */
export const pictureOf = (u: Account & { picture?: string }) => (u.picture ? `/api/social/people/${u.id}/picture?v=${encodeURIComponent(u.picture)}` : undefined);

/** The accounts module's state; oidc is the provider's issuer, when there is one, account its account page when it is
 * kipitid. */
export type AuthState = AccountsState<User> & { oidc?: string; account?: string; /** The look kipitid's admin has the app take, unset for its own. */ theme?: AppTheme };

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
  /** Its whole downloads, through any share. */
  downloads: number;
};

export type ShareState = "active" | "ended" | "missing" | "locked";
export type EndReason = "limit" | "expired" | "revoked" | "file_deleted";

/** A share: a link to one file or several. name is what the recipient sees, the display name or the file's. */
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
  /** Whether its creator gets an email at each finished download. */
  notifyOnDownload: boolean;
  failedAttempts: number;
  createdAt: string;
  /** The user who made it; absent once deleted. */
  createdBy?: string;
  /** The first of files. */
  file: SharedFile;
  /** Every file it shares, each with its whole downloads through it. */
  files: (SharedFile & { downloads: number })[];
  recap: Recap;
};

export type SharedFile = { id: string; path: string; size: number; origin: "upload" | "drop"; missingAt?: string };

/** What a share's recipients did with it: sessions opened, bytes sent, how long its sessions were sending, the speed
 * while sending (bytes a second, 0 before any), when it last sent, and the requests sending its files now. */
export type Recap = { visits: number; bytesSent: number; sendingMs: number; speed: number; lastSentAt: string | null; downloading: number };

/** What a new share asks for; expiresIn in seconds. */
export type NewShare = {
  /** One of fileId, fileIds and folder (every file under it now). */
  fileId?: string;
  fileIds?: string[];
  folder?: string;
  password?: string;
  maxDownloads?: number;
  expiresIn: number;
  deleteFileOnEnd: boolean;
  notifyOnDownload?: boolean;
  displayName?: string;
};

/** A change to a share: a field left out keeps its value; password "" removes it, maxDownloads null is unlimited. */
export type ShareEdit = {
  displayName?: string;
  password?: string;
  maxDownloads?: number | null;
  expiresIn?: number;
  deleteFileOnEnd?: boolean;
  notifyOnDownload?: boolean;
};

/** A resumable upload of the signed-in user's, not whole yet. */
export type PendingUpload = { id: string; name: string; length: number; offset: number; createdAt: string; updatedAt: string };

/** An API token; its secret is shown once, when it is made (NewToken). */
export type Token = { id: string; name: string; userId: string; userName: string; createdAt: string; lastUsedAt?: string };
export type NewToken = Token & { secret: string };

/** GET /api/v1/status: activeShares counts the ended shares downloaded from in the last 15 minutes too, shares only
 * those active now (the header's count); free is what an upload may take. */
export type Status = { activeShares: number; downloading: number; shares: number; files: number; bytes: number; lockedShares: number; free: number; version: string };

export type EventKind =
  | "upload"
  | "drop"
  | "missing"
  | "delete"
  | "download"
  | "ended"
  | "wrong_password"
  | "locked"
  | "password_viewed"
  | "edited";

/** An event of the activity log: shareName and filePath name them as they are now, "" once gone; detail is an ended
 * share's reason. */
export type ActivityEvent = {
  id: string;
  kind: EventKind;
  shareId?: string;
  fileId?: string;
  ip?: string;
  detail?: string;
  at: string;
  shareName?: string;
  filePath?: string;
};

export const api = {
  authState: () => request<AuthState>("/auth/state"),
  files: () => request<LibraryFile[]>("/v1/files"),
  deleteFile: (id: string) => request<void>(`/v1/files/${id}`, { method: "DELETE" }),
  deleteFolder: (path: string) => request<void>(`/v1/folders?${new URLSearchParams({ path })}`, { method: "DELETE" }),
  uploads: () => request<PendingUpload[]>("/v1/uploads"),
  cancelUpload: (id: string) => request<void>(`/v1/uploads/${id}`, { method: "DELETE" }),
  shares: () => request<Share[]>("/v1/shares?state=all"),
  createShare: (s: NewShare) => request<Share>("/v1/shares", { method: "POST", body: JSON.stringify(s) }),
  sharePassword: (id: string) => request<{ password: string }>(`/v1/shares/${id}/password`),
  editShare: (id: string, e: ShareEdit) => request<Share>(`/v1/shares/${id}`, { method: "PATCH", body: JSON.stringify(e) }),
  revokeShare: (id: string) => request<void>(`/v1/shares/${id}`, { method: "DELETE" }),
  status: () => request<Status>("/v1/status"),
  activity: (before = "") => request<ActivityEvent[]>(`/v1/history${before && `?before=${encodeURIComponent(before)}`}`),
  tokens: () => request<Token[]>("/v1/tokens"),
  createToken: (name: string) => request<NewToken>("/v1/tokens", { method: "POST", body: JSON.stringify({ name }) }),
  revokeToken: (id: string) => request<void>(`/v1/tokens/${id}`, { method: "DELETE" }),
};
