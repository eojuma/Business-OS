import { can as roleCan, type Permission } from "@business-os/shared";
import { useAuth } from "./useAuth";

export function usePermissions() {
  const { user, loading } = useAuth();
  const role = user?.role ?? null;

  return {
    role,
    loading,
    can: (permission: Permission) => roleCan(role, permission),
  };
}
