import { useMe as useAccount } from "@kipit-labs/accounts";

import { api, type User } from "./api";

/** The sign-in state with kipitshare's own fields; the accounts package reads the same query. */
export const authQuery = { queryKey: ["auth"], queryFn: api.authState, staleTime: Infinity } as const;

/** Pages only for the signed out: App shows them instead of the router's. */
export const signedOutPaths = ["/login", "/register", "/forgot-password", "/link-account"];

/** The signed-in user: only the signed-in app calls it. */
export const useMe = () => useAccount<User>();
