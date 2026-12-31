import { MutationCache, QueryCache, QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { ThemeProvider } from "next-themes";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { createBrowserRouter, Navigate, RouterProvider } from "react-router";
import { toast } from "sonner";
import { noteStepUp } from "@kipit-labs/accounts";
import { setPageTitle } from "@kipit-labs/kipitidy/page-title";
import { Toaster } from "@kipit-labs/kipitidy/sonner";
import { TooltipProvider } from "@kipit-labs/kipitidy/tooltip";

import "./index.css";
import i18n from "./i18n";
import { App } from "./App";
import { ApiError } from "./lib/api";
import { errorMessage } from "./lib/errors";
import { AdminAudit, AdminLayout, AdminMembers } from "./features/admin/Admin";

import { Layout } from "./features/layout/Layout";
import { LibraryPage } from "./features/library/Library";
import { Me } from "./features/me/Me";
import { SharesPage } from "./features/shares/Shares";
import { ActivityPage } from "./features/activity/Activity";
import { Theme } from "./features/layout/Theme";
import { TokensPage } from "./features/tokens/Tokens";

// A 401 anywhere means the session (or the sign-in waiting for its second step) is gone: re-check auth to show the
// sign-in. An admin action asking for a fresh second factor turns the admin pages to asking for one.
const onError = (err: Error) => {
  if (err instanceof ApiError && err.status === 401) void queryClient.invalidateQueries({ queryKey: ["auth"] });
  noteStepUp(queryClient, err);
};
declare module "@tanstack/react-query" {
  interface Register {
    // error: the toast title when the mutation fails. false when the caller shows the error itself.
    mutationMeta: { error?: string | false };
  }
}

const queryClient: QueryClient = new QueryClient({
  queryCache: new QueryCache({ onError }),
  mutationCache: new MutationCache({
    onError: (err, _vars, _ctx, mutation) => {
      onError(err);
      const title = mutation.meta?.error;
      if (title !== false) toast.error(title ?? i18n.t("errors.generic"), { description: errorMessage(err) });
    },
  }),
  defaultOptions: {
    queries: { retry: (n, err) => !(err instanceof ApiError && err.status < 500) && n < 2 },
  },
});

const router = createBrowserRouter([
  {
    path: "/",
    element: <App />,
    children: [
      {
        element: <Layout />,
        children: [
          { index: true, element: <LibraryPage /> },
          { path: "shares", element: <SharesPage /> },
          { path: "activity", element: <ActivityPage /> },
          { path: "tokens", element: <TokensPage /> },
          { path: "settings", element: <Me /> },
          {
            path: "admin",
            element: <AdminLayout />,
            children: [
              { index: true, element: <AdminMembers /> },
              { path: "invites", element: <Navigate to="/admin" replace /> }, // a page of its own once
              { path: "audit", element: <AdminAudit /> },
            ],
          },
          { path: "*", element: <Navigate to="/" replace /> },
        ],
      },
    ],
  },
], { basename: import.meta.env.BASE_URL.replace(/\/$/, "") || undefined }); // the demo's is a folder

setPageTitle({ app: "kipitshare" });

createRoot(document.getElementById("root")!).render(
  <StrictMode>
    <ThemeProvider attribute="class" defaultTheme="system" enableSystem disableTransitionOnChange>
      <QueryClientProvider client={queryClient}>
        <Theme />
        <TooltipProvider>
          <RouterProvider router={router} />
          <Toaster position="top-center" mobilePosition="top-center" />
        </TooltipProvider>
      </QueryClientProvider>
    </ThemeProvider>
  </StrictMode>,
);
