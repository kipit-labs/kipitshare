import { Navigate, Outlet, useLocation } from "react-router";
import { AdminGate, AuditLog } from "@kipit-labs/accounts";

import { isAdmin } from "@/lib/api";
import { useMe } from "@/lib/auth";

export { Invites as AdminInvites, Members as AdminMembers } from "@kipit-labs/accounts";

/** The admin's pages: people, invites and the audit log. They need a second factor, passed within the last minutes, but
 * where the server lets go of it. */
export function AdminLayout() {
  const me = useMe();
  if (!isAdmin(me)) return <Navigate to="/settings" replace />;
  return (
    <AdminGate>
      <Outlet />
    </AdminGate>
  );
}

/** The accounts' security events; the filters are the page's query. */
export function AdminAudit() {
  return <AuditLog search={useLocation().search} />;
}
